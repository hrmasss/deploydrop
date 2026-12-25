package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// streamStats is what the stream holder counted.
//
// Every opened stream ends in exactly one of three ways:
// completed (the end marker arrived), cut (the body ended or stalled
// before the marker), or stillOpen (we closed it ourselves because the
// run was over). So opened == completed + cut + stillOpen.
type streamStats struct {
	opened     int
	completed  int
	cut        int
	stillOpen  int
	openFailed int
	cutCauses  map[string]int
	openCauses map[string]int
}

type streamHolder struct {
	url    string
	marker []byte
	idle   time.Duration // a stream with no bytes for this long counts as cut
	retry  time.Duration // wait after a failed open
	client *http.Client

	mu    sync.Mutex
	stats streamStats
}

func newStreamHolder(url, marker string, idle time.Duration) *streamHolder {
	return &streamHolder{
		url:    url,
		marker: []byte(marker),
		idle:   idle,
		retry:  500 * time.Millisecond,
		// One connection per stream, no client timeout: a stream may
		// run for as long as the server likes. The idle timer in one()
		// is the only clock.
		client: &http.Client{Transport: &http.Transport{DisableKeepAlives: true}},
		stats: streamStats{
			cutCauses:  map[string]int{},
			openCauses: map[string]int{},
		},
	}
}

// hold keeps n streams open until ctx is done. Each slot reopens its
// stream as soon as the previous one ends.
//
// The slots open their first stream spread evenly over spread. Streams
// that all start together are all at the same point in their reply when
// the deploy hits, and then they are all cut or all spared together.
func (h *streamHolder) hold(ctx context.Context, n int, spread time.Duration) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sleep(ctx, spread*time.Duration(i)/time.Duration(n))
			for ctx.Err() == nil {
				if !h.one(ctx) {
					sleep(ctx, h.retry)
				}
			}
		}()
	}
	wg.Wait()
}

// one opens a single stream, reads it to its end and records how it
// ended. It returns false when the stream could not be opened.
func (h *streamHolder) one(ctx context.Context) (opened bool) {
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The idle timer covers the open and every read after it.
	var stalled atomic.Bool
	idle := time.AfterFunc(h.idle, func() {
		stalled.Store(true)
		cancel()
	})
	defer idle.Stop()

	req, err := http.NewRequestWithContext(sctx, http.MethodGet, h.url, nil)
	if err != nil {
		h.count(func(s *streamStats) { s.openFailed++; s.openCauses["bad url"]++ })
		return false
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := h.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return false // the run ended while we were opening
		}
		cause := classify(err)
		if stalled.Load() {
			cause = "timeout"
		}
		h.count(func(s *streamStats) { s.openFailed++; s.openCauses[cause]++ })
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		cause := strconv.Itoa(resp.StatusCode)
		h.count(func(s *streamStats) { s.openFailed++; s.openCauses[cause]++ })
		return false
	}
	h.count(func(s *streamStats) { s.opened++ })

	found, err := readUntil(resp.Body, h.marker, func() { idle.Reset(h.idle) })
	switch {
	case found:
		h.count(func(s *streamStats) { s.completed++ })
	case ctx.Err() != nil:
		h.count(func(s *streamStats) { s.stillOpen++ })
	case stalled.Load():
		h.count(func(s *streamStats) { s.cut++; s.cutCauses["stalled"]++ })
	case err == io.EOF:
		// The server or a proxy ended the response cleanly, but the
		// marker never came.
		h.count(func(s *streamStats) { s.cut++; s.cutCauses["closed early"]++ })
	default:
		cause := classify(err)
		h.count(func(s *streamStats) { s.cut++; s.cutCauses[cause]++ })
	}
	return true
}

func (h *streamHolder) count(f func(*streamStats)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f(&h.stats)
}

// readUntil reads r until marker shows up or r ends. It returns true as
// soon as the marker is seen. Otherwise it returns false and the read
// error (io.EOF for a clean end). onRead runs after every read that
// returned bytes.
func readUntil(r io.Reader, marker []byte, onRead func()) (bool, error) {
	buf := make([]byte, 4096)
	var window []byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			onRead()
			window = append(window, buf[:n]...)
			if bytes.Contains(window, marker) {
				return true, nil
			}
			// Keep only the tail that could be the start of a marker
			// split across two reads.
			if keep := len(marker) - 1; len(window) > keep {
				window = append(window[:0], window[len(window)-keep:]...)
			}
		}
		if err != nil {
			return false, err
		}
	}
}
