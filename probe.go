package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// result is one probe request. cause is empty when it succeeded.
type result struct {
	sent  time.Time
	cause string
}

type prober struct {
	url     string
	rate    float64 // requests per second
	timeout time.Duration
	client  *http.Client

	mu      sync.Mutex
	results []result // indexed by send order
	wg      sync.WaitGroup
}

func newProber(url string, rate float64, timeout time.Duration) *prober {
	return &prober{
		url:     url,
		rate:    rate,
		timeout: timeout,
		// A new connection for every request. Each probe then answers
		// "can a new client get through right now", and Go's silent
		// retry on a dead keep-alive connection cannot hide a failure.
		client: &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{DisableKeepAlives: true},
		},
	}
}

// run sends requests until ctx is done, then waits for the ones still
// in flight. Request n goes out at start + n/rate whether or not the
// earlier ones have come back, so a slow server cannot slow the probe.
func (p *prober) run(ctx context.Context) {
	interval := time.Duration(float64(time.Second) / p.rate)
	start := time.Now()
	for n := 0; ; n++ {
		due := start.Add(time.Duration(n) * interval)
		select {
		case <-ctx.Done():
			p.wg.Wait()
			return
		case <-time.After(time.Until(due)):
		}
		p.mu.Lock()
		p.results = append(p.results, result{sent: time.Now(), cause: "pending"})
		p.mu.Unlock()
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			cause := p.one()
			p.mu.Lock()
			p.results[n].cause = cause
			p.mu.Unlock()
		}()
	}
}

// one sends a single request and returns why it failed, or "".
// It does not use the run context: a request already sent gets its
// full timeout to finish.
func (p *prober) one() string {
	resp, err := p.client.Get(p.url)
	if err != nil {
		return classify(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return strconv.Itoa(resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return classify(err)
	}
	return ""
}

// classify turns a network error into a short cause for the report.
func classify(err error) string {
	var netErr net.Error
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr):
		return "dns"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	}
	return "other"
}

// probeStats is the summary of a finished probe run.
type probeStats struct {
	sent       int
	failed     int
	causes     map[string]int
	longestGap time.Duration
}

// summarize counts failures and finds the longest gap. A gap runs from
// the send time of the first request in a row of failures to the send
// time of the next request that succeeded, or to end if none did.
func summarize(results []result, end time.Time) probeStats {
	s := probeStats{sent: len(results), causes: map[string]int{}}
	var gapStart time.Time
	inGap := false
	closeGap := func(at time.Time) {
		if d := at.Sub(gapStart); inGap && d > s.longestGap {
			s.longestGap = d
		}
		inGap = false
	}
	for _, r := range results {
		if r.cause == "" {
			closeGap(r.sent)
			continue
		}
		s.failed++
		s.causes[r.cause]++
		if !inGap {
			inGap, gapStart = true, r.sent
		}
	}
	closeGap(end)
	return s
}
