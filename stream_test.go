package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestReadUntil(t *testing.T) {
	noop := func() {}
	// One byte per read, so the marker is always split across reads.
	found, _ := readUntil(iotest.OneByteReader(strings.NewReader("data: a\n\ndata: [DONE]\n\n")), []byte("[DONE]"), noop)
	if !found {
		t.Error("marker split across reads was not found")
	}
	found, err := readUntil(strings.NewReader("data: a\n\ndata: [DON"), []byte("[DONE]"), noop)
	if found || err != io.EOF {
		t.Errorf("truncated marker: found=%v err=%v, want false and io.EOF", found, err)
	}
}

// streamServer serves one kind of stream ending, picked by path.
func streamServer() *httptest.Server {
	tick := func(w http.ResponseWriter) {
		fmt.Fprint(w, "data: tick\n\n")
		w.(http.Flusher).Flush()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/complete", func(w http.ResponseWriter, r *http.Request) {
		tick(w)
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	mux.HandleFunc("/closed-early", func(w http.ResponseWriter, r *http.Request) {
		tick(w) // the handler returns, the reply ends cleanly, no marker
	})
	mux.HandleFunc("/dropped", func(w http.ResponseWriter, r *http.Request) {
		tick(w)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close() // connection gone in the middle of a chunked reply
	})
	mux.HandleFunc("/forever", func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			tick(w)
			time.Sleep(10 * time.Millisecond)
		}
	})
	mux.HandleFunc("/stalled", func(w http.ResponseWriter, r *http.Request) {
		tick(w)
		<-r.Context().Done()
	})
	mux.HandleFunc("/unavailable", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusServiceUnavailable)
	})
	return httptest.NewServer(mux)
}

func TestStreamEndings(t *testing.T) {
	srv := streamServer()
	defer srv.Close()

	tests := []struct {
		path string
		want string // which counter every stream must land in
	}{
		{"/complete", "completed"},
		{"/closed-early", "cut: closed early"},
		{"/dropped", "cut: eof"},
		{"/stalled", "cut: stalled"},
		{"/forever", "still open"},
		{"/unavailable", "open failed: 503"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			h := newStreamHolder(srv.URL+tt.path, "[DONE]", 100*time.Millisecond)
			h.retry = 20 * time.Millisecond
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			h.hold(ctx, 2, 0)

			s := h.stats
			if s.opened != s.completed+s.cut+s.stillOpen {
				t.Errorf("opened %d != completed %d + cut %d + still open %d", s.opened, s.completed, s.cut, s.stillOpen)
			}
			// A stream that was mid-flight when the test ended is
			// "still open". Everything else must be in the wanted counter.
			got := map[string]int{"completed": s.completed}
			for cause, n := range s.cutCauses {
				got["cut: "+cause] = n
			}
			for cause, n := range s.openCauses {
				got["open failed: "+cause] = n
			}
			if tt.want == "still open" {
				if s.stillOpen != 2 || s.cut != 0 || s.completed != 0 {
					t.Errorf("want 2 still open and nothing else, got %+v", s)
				}
				return
			}
			if got[tt.want] == 0 {
				t.Errorf("want some in %q, got %+v", tt.want, s)
			}
			for name, n := range got {
				if name != tt.want && n != 0 {
					t.Errorf("%d landed in %q, want all in %q", n, name, tt.want)
				}
			}
		})
	}
}
