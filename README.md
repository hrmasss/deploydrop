# deploydrop

One command that wraps a deploy and counts what the deploy dropped:
failed requests, and streamed replies cut before they finished.

    deploydrop run --url https://app.example/healthz --rate 20 \
      --stream-url https://app.example/chat/stream --streams 5 -- ./deploy.sh

    command   exit 0 after 32.5 s
    requests  1290 sent, 0 failed, longest gap 0.0 s
    streams   25 opened, 15 completed, 5 cut before the end marker (5 x eof), 5 still open at the end, 0 failed to open
    verdict   FAIL (budget: 0 failed, 0 cut)

That output is a real run: a Docker Swarm rolling update of the demo
server in this repo. Every plain request was answered, and five streamed
replies were cut off halfway. A request probe alone would have called
that deploy clean.

## What it does

- Runs your deploy command.
- Sends a plain request to `--url` at a fixed rate, from 2 s before the
  command starts until 30 s after it exits. The rate does not drop when
  the server slows down. A stalled server shows up as timeouts, not as
  fewer requests.
- Holds `--streams` streams open on `--stream-url` (server-sent events or
  any chunked HTTP reply) and reopens each one when it ends. A stream
  that ends before the end marker arrived is counted as cut.
- Prints failures by cause, the longest gap, and one verdict line.
  Exits 1 when the run is over budget.
- Appends a markdown summary to `$GITHUB_STEP_SUMMARY` when that is set,
  or to the file given with `--summary`.

## Install from source

Needs Go 1.27 or newer. There are no dependencies outside the standard
library.

    git clone https://github.com/hrmasss/deploydrop
    cd deploydrop
    go build -o bin/ . ./demo

This builds `bin/deploydrop` and `bin/demo`, the demo server.

## Quick start

Start the demo server. It answers `/healthz` and serves a 15 s stream on
`/stream`.

    bin/demo --addr 127.0.0.1:41090 &

Wrap a "deploy" that does nothing:

    bin/deploydrop run --url http://127.0.0.1:41090/healthz \
      --stream-url http://127.0.0.1:41090/stream --after 20s -- sleep 3

    command   exit 0 after 3.0 s
    requests  501 sent, 0 failed, longest gap 0.0 s
    streams   10 opened, 5 completed, 0 cut before the end marker, 5 still open at the end, 0 failed to open
    verdict   PASS (budget: 0 failed, 0 cut)

Now wrap one that kills the server and starts it again a second later:

    bin/deploydrop run --url http://127.0.0.1:41090/healthz \
      --stream-url http://127.0.0.1:41090/stream --after 20s -- \
      sh -c 'pkill -KILL -x demo; sleep 1; bin/demo --addr 127.0.0.1:41090 &'

    command   exit 0 after 1.0 s
    requests  461 sent, 20 failed (20 x refused), longest gap 1.0 s
    streams   15 opened, 5 completed, 5 cut before the end marker (5 x eof), 5 still open at the end, 15 failed to open (15 x refused)
    verdict   FAIL (budget: 0 failed, 0 cut)

The first command exits 0 and the second exits 1. Stop the demo server
with `pkill -x demo`.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--url` | required | URL to probe |
| `--rate` | 20 | probe requests per second |
| `--timeout` | 2s | a probe with no full reply by then has failed |
| `--stream-url` | none | URL of a streaming endpoint |
| `--streams` | 5 | streams to hold open on `--stream-url` |
| `--end-marker` | `[DONE]` | text that marks a stream as finished |
| `--stream-idle` | 10s | a stream with no bytes for this long counts as cut |
| `--before` | 2s | probe this long before starting the command; the streams open spread over this time |
| `--after` | 30s | keep probing this long after the command exits |
| `--max-failed` | 0 | budget: failed requests allowed |
| `--max-cut` | 0 | budget: cut streams allowed |
| `--summary` | `$GITHUB_STEP_SUMMARY` | append a markdown summary to this file |

Exit codes: 0 inside the budget, 1 over the budget, 2 bad usage, 3 the
wrapped command failed.

## How it counts

**Requests.** Every probe opens a new connection. A probe fails when the
status is 400 or above, or when no full reply arrives within `--timeout`.
Failures are grouped by cause:

| Cause | Meaning |
|---|---|
| `502`, `503`, ... | the HTTP status |
| `refused` | nothing was listening |
| `reset` | the connection was reset |
| `eof` | the connection closed before a full reply |
| `timeout` | no full reply within `--timeout` |
| `dns` | the name did not resolve |
| `other` | anything else |

**Longest gap.** The longest stretch with no successful probe. It runs
from the send time of the first failed probe in a row to the send time of
the next one that succeeded.

**Streams.** Every opened stream ends in exactly one of three ways:

| Ending | Meaning |
|---|---|
| completed | the end marker arrived |
| cut | the reply ended, or went silent for `--stream-idle`, before the marker |
| still open | deploydrop closed it because the run was over |

A cut stream has a cause too: `closed early` when the reply ended cleanly
without the marker, `stalled` when it went silent, or one of the
connection causes above. Streams that could not be opened at all are
counted apart as "failed to open". They are not in the budget, because
the request probe already covers "the server did not answer".

## Measurements

MEASUREMENTS

## Limits

- HTTP only. No WebSocket.
- It cannot tell which version of your app answered a request.
- It probes from one place, the machine it runs on. It sees what that
  machine sees, not what users in another network see.
- Every probe uses a new connection. A client that keeps connections
  alive across the deploy can see something different.
- The stream check needs an end marker in the reply. A streaming endpoint
  that just stops when it is done cannot be told apart from one that was
  cut.
- Streams are opened only by GET, with no request body and no extra
  headers. An endpoint that needs a POST or a token cannot be held open.
- The measurements above are one box, one demo server and a handful of
  runs per setup. They show what each setup does by default to this
  server. They are not a ranking.
- There is no release and no package yet. Build it from source.

## Where this sits

[k6](https://github.com/grafana/k6) with the
[xk6-sse](https://github.com/phymbert/xk6-sse) extension can be scripted
to hold streams open and check how they end. It is a load testing tool,
so you write the test, start it beside the deploy and read the result
yourself. Cloud Foundry's
[uptimer](https://github.com/cloudfoundry/uptimer) wraps a command and
measures availability while it runs, for Cloud Foundry only. deploydrop
is the small version of both: it wraps any deploy command, and the
number it adds is the count of cut streams.

## Licence

MIT. See [LICENSE](LICENSE).
