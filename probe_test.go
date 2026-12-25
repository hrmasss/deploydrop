package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A server that never answers must not slow the probe down: the same
// number of requests goes out, and they all count as failed.
func TestRateHoldsWhenServerStalls(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	p := newProber(srv.URL, 50, 200*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	p.run(ctx)

	s := summarize(p.results, time.Now())
	if s.sent < 45 || s.sent > 55 {
		t.Errorf("sent %d requests in 1 s at 50/s, want about 50", s.sent)
	}
	if s.failed != s.sent || s.causes["timeout"] != s.sent {
		t.Errorf("want all %d failed as timeout, got %d failed, causes %v", s.sent, s.failed, s.causes)
	}
}

func TestProbeCauses(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/502", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(502) })
	mux.HandleFunc("/drop", func(w http.ResponseWriter, r *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	})
	srv := httptest.NewServer(mux)
	closed := httptest.NewServer(nil)
	closed.Close() // nothing listens here any more

	for url, want := range map[string]string{
		srv.URL + "/ok":   "",
		srv.URL + "/502":  "502",
		srv.URL + "/drop": "eof",
		closed.URL:        "refused",
	} {
		if got := newProber(url, 1, time.Second).one(); got != want {
			t.Errorf("%s: cause %q, want %q", url, got, want)
		}
	}
	srv.Close()
}

func TestSummarizeGap(t *testing.T) {
	t0 := time.Now()
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	results := []result{
		{at(0), ""},
		{at(100), "502"}, // gap of 200 ms: 100 to 300
		{at(200), "502"},
		{at(300), ""},
		{at(400), "refused"}, // gap of 600 ms: 400 to the end at 1000
		{at(500), "refused"},
	}
	s := summarize(results, at(1000))
	if s.sent != 6 || s.failed != 4 || s.causes["502"] != 2 || s.causes["refused"] != 2 {
		t.Errorf("counts wrong: %+v", s)
	}
	if s.longestGap != 600*time.Millisecond {
		t.Errorf("longest gap %s, want 600ms", s.longestGap)
	}
}

func TestBudget(t *testing.T) {
	r := report{probe: probeStats{failed: 2}, streams: &streamStats{cut: 1}, maxFailed: 2, maxCut: 1}
	if !r.pass() {
		t.Error("exactly on budget should pass")
	}
	r.streams.cut = 2
	if r.pass() {
		t.Error("one cut stream over budget should fail")
	}
}
