// Command demo is a tiny server to try deploydrop against.
//
//	GET /healthz  answers "ok"
//	GET /stream   server-sent events: one tick every 250 ms for
//	              --stream-seconds, then "data: [DONE]"
//
// On SIGTERM it stops accepting connections and lets requests in flight
// finish, like a well-behaved app. It sets no limit of its own on that:
// how long a stream gets to finish is up to whatever stops the process.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	streamSeconds := flag.Int("stream-seconds", 15, "how long one /stream reply lasts")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher := w.(http.Flusher)
		for i := 0; i < *streamSeconds*4; i++ {
			fmt.Fprintf(w, "data: tick %d\n\n", i)
			flusher.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})

	srv := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	log.Printf("demo listening on %s", *addr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
	<-stop
	log.Print("shutting down, waiting for requests in flight")
	srv.Shutdown(context.Background())
}
