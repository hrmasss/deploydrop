// Command deploydrop wraps a deploy command and counts what the deploy
// dropped: failed requests, and streamed replies cut before they finished.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const usage = `usage: deploydrop run --url URL [flags] -- command [args...]

Probes URL at a fixed rate while the command runs and for a while after,
holds streams open on the stream URL, and reports what failed.

Exit code: 0 inside the budget, 1 over the budget, 2 bad usage,
3 the command itself failed.

flags:
`

func main() {
	if len(os.Args) < 2 || os.Args[1] != "run" {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	fs := flag.NewFlagSet("deploydrop run", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	var (
		url       = fs.String("url", "", "URL to probe (required)")
		rate      = fs.Float64("rate", 20, "probe requests per second")
		timeout   = fs.Duration("timeout", 2*time.Second, "a probe with no full reply by then has failed")
		streamURL = fs.String("stream-url", "", "URL of a streaming endpoint (SSE or chunked HTTP)")
		streams   = fs.Int("streams", 5, "streams to hold open on --stream-url")
		marker    = fs.String("end-marker", "[DONE]", "text that marks a stream as finished")
		idle      = fs.Duration("stream-idle", 10*time.Second, "a stream with no bytes for this long counts as cut")
		before    = fs.Duration("before", 2*time.Second, "probe this long before starting the command; the streams open spread over this time")
		after     = fs.Duration("after", 30*time.Second, "keep probing this long after the command exits")
		maxFailed = fs.Int("max-failed", 0, "budget: failed requests allowed")
		maxCut    = fs.Int("max-cut", 0, "budget: cut streams allowed")
		summary   = fs.String("summary", os.Getenv("GITHUB_STEP_SUMMARY"), "append a markdown summary to this file")
	)
	fs.Parse(os.Args[2:])
	if *url == "" || fs.NArg() == 0 || *rate <= 0 {
		fs.Usage()
		os.Exit(2)
	}

	// Ctrl-C or SIGTERM ends the run early. The report is still printed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	probing, stopProbing := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	p := newProber(*url, *rate, *timeout)
	wg.Add(1)
	go func() { defer wg.Done(); p.run(probing) }()

	var h *streamHolder
	if *streamURL != "" && *streams > 0 {
		h = newStreamHolder(*streamURL, *marker, *idle)
		wg.Add(1)
		go func() { defer wg.Done(); h.hold(probing, *streams, *before) }()
	}

	r := report{cmdExit: -1, maxFailed: *maxFailed, maxCut: *maxCut}
	if sleep(ctx, *before) {
		r.cmdExit, r.cmdDuration = runCommand(ctx, fs.Args())
		sleep(ctx, *after)
	}
	stopProbing()
	end := time.Now()
	wg.Wait()

	r.probe = summarize(p.results, end)
	if h != nil {
		r.streams = &h.stats
	}
	fmt.Print("\n" + r.text())
	if *summary != "" {
		if err := appendFile(*summary, r.markdown()); err != nil {
			fmt.Fprintln(os.Stderr, "deploydrop: summary:", err)
		}
	}
	switch {
	case !r.pass():
		os.Exit(1)
	case r.cmdExit != 0:
		os.Exit(3)
	}
}

// runCommand runs the wrapped command with our stdin, stdout and stderr
// and returns its exit code and how long it took. If ctx is cancelled
// the command gets an interrupt, not a kill.
func runCommand(ctx context.Context, args []string) (int, time.Duration) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	start := time.Now()
	err := cmd.Run()
	took := time.Since(start)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, took
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), took
	}
	fmt.Fprintln(os.Stderr, "deploydrop:", err)
	return -1, took
}

// sleep waits for d. It returns false if ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func appendFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
