package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// report is everything one run measured, plus the budget it is judged by.
type report struct {
	cmdExit     int // exit code of the wrapped command, -1 if it never ran
	cmdDuration time.Duration
	probe       probeStats
	streams     *streamStats // nil when no stream URL was given
	maxFailed   int
	maxCut      int
}

// pass reports whether the run stayed inside the budget.
func (r report) pass() bool {
	if r.probe.failed > r.maxFailed {
		return false
	}
	return r.streams == nil || r.streams.cut <= r.maxCut
}

func (r report) verdict() string {
	if r.pass() {
		return "PASS"
	}
	return "FAIL"
}

func (r report) budget() string {
	if r.streams == nil {
		return fmt.Sprintf("%d failed", r.maxFailed)
	}
	return fmt.Sprintf("%d failed, %d cut", r.maxFailed, r.maxCut)
}

// text is the report for a terminal.
func (r report) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "command   exit %d after %s\n", r.cmdExit, seconds(r.cmdDuration))
	fmt.Fprintf(&b, "requests  %d sent, %d failed%s, longest gap %s\n",
		r.probe.sent, r.probe.failed, causes(r.probe.causes), seconds(r.probe.longestGap))
	if s := r.streams; s != nil {
		fmt.Fprintf(&b, "streams   %d opened, %d completed, %d cut before the end marker%s, %d still open at the end, %d failed to open%s\n",
			s.opened, s.completed, s.cut, causes(s.cutCauses), s.stillOpen, s.openFailed, causes(s.openCauses))
	}
	fmt.Fprintf(&b, "verdict   %s (budget: %s)\n", r.verdict(), r.budget())
	return b.String()
}

// markdown is the same report as a table, for a CI job summary.
func (r report) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### deploydrop: %s\n\n", r.verdict())
	b.WriteString("| | |\n|---|---|\n")
	fmt.Fprintf(&b, "| Command | exit %d after %s |\n", r.cmdExit, seconds(r.cmdDuration))
	fmt.Fprintf(&b, "| Requests sent | %d |\n", r.probe.sent)
	fmt.Fprintf(&b, "| Requests failed | %d%s |\n", r.probe.failed, causes(r.probe.causes))
	fmt.Fprintf(&b, "| Longest gap | %s |\n", seconds(r.probe.longestGap))
	if s := r.streams; s != nil {
		fmt.Fprintf(&b, "| Streams opened | %d |\n", s.opened)
		fmt.Fprintf(&b, "| Streams completed | %d |\n", s.completed)
		fmt.Fprintf(&b, "| Streams cut before the end marker | %d%s |\n", s.cut, causes(s.cutCauses))
		fmt.Fprintf(&b, "| Streams still open at the end | %d |\n", s.stillOpen)
		fmt.Fprintf(&b, "| Stream opens failed | %d%s |\n", s.openFailed, causes(s.openCauses))
	}
	fmt.Fprintf(&b, "| Budget | %s |\n", r.budget())
	return b.String()
}

// causes formats a count per cause as " (31 x 502, 6 x reset)", most
// common first. It returns "" for an empty map.
func causes(m map[string]int) string {
	if len(m) == 0 {
		return ""
	}
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if m[names[i]] != m[names[j]] {
			return m[names[i]] > m[names[j]]
		}
		return names[i] < names[j]
	})
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%d x %s", m[name], name)
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%.1f s", d.Seconds())
}
