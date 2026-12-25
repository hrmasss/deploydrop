# Measurements

What each setup dropped when it redeployed the demo server from this
repo. One box, five runs per row.

<!-- table: paste the output of results/table.sh between these markers -->
| Variant | Runs | Requests failed | Longest gap, s | Streams cut, of 10 held | Deploy took, s | Load before |
|---|---|---|---|---|---|---|
| compose-recreate | 5 | 206 (206 to 207) | 10.3 (10.3 to 10.4) | 4 (4 to 4) | 10.5 (10.4 to 10.5) | 1.45 (1.30 to 1.55) |
| compose-proxy | 5 | 205 (204 to 206) | 10.2 (10.2 to 10.3) | 4 (4 to 4) | 10.4 (10.4 to 10.5) | 1.01 (0.31 to 1.39) |
| swarm-rolling | 5 | 0 (0 to 0) | 0.0 (0.0 to 0.0) | 3 (2 to 5) | 39.7 (31.4 to 84.9) | 0.21 (0.04 to 0.49) |
| kamal-default | 5 | 0 (0 to 0) | 0.0 (0.0 to 0.0) | 0 (0 to 0) | 16.9 (16.9 to 18.4) | 0.34 (0.17 to 0.69) |
| kubernetes-rolling | 5 | 14 (13 to 17) | 0.5 (0.5 to 0.5) | 0 (0 to 0) | 1.0 (1.0 to 1.0) | 0.45 (0.25 to 0.90) |
| kubernetes-rolling-delay | 5 | 0 (0 to 0) | 0.0 (0.0 to 0.0) | 0 (0 to 0) | 1.0 (1.0 to 1.2) | 0.44 (0.28 to 0.61) |
| coolify | 0 | not measured | | | | |
<!-- end table -->

Each cell is the median of the runs, with the lowest and the highest run
in brackets. `results/table.sh` builds the table from the files in
[raw/](raw/), one file per run.

## What was measured

- **The app.** `demo/` from this repo. `/healthz` answers at once.
  `/stream` sends server-sent events for 15 s and then an end marker. On
  SIGTERM it stops accepting connections and lets requests in flight
  finish, with no time limit of its own.
- **The deploy.** A redeploy of the same image: whatever each tool does
  to replace running containers with new ones.
- **The probe.** `deploydrop run --rate 20 --streams 10 --before 15s`.
  That is 20 plain requests per second, and 10 streams whose first opens
  are spread over 15 s, so they are at evenly spread ages when the deploy
  starts. Probing goes on for 30 s after the deploy command exits.
- **The box.** One Linux VM, 6 cores, 13 GB of memory, shared with other
  work. Each run waited until the 1-minute load average was below 2.0.
  The load before and after is in every raw file.

The 15 s stream length is a choice, and the stream column depends on it.
It is longer than Docker's 10 s default stop timeout and shorter than
the 30 s defaults of Kubernetes and Kamal. Nothing here says what happens
to a reply that runs longer than 30 s.

## Row by row

**compose-recreate.** `docker compose up -d --force-recreate`, port
published straight from the container. The old container is stopped
before the new one starts, so every probe fails in between. The causes
were connection errors, nearly all of them resets. The old container stopped
listening on SIGTERM and then waited for its streams. Compose gives a
container 10 s to stop by default
([stop_grace_period](https://docs.docker.com/reference/compose-file/services/#stop_grace_period)),
each deploy took 10.4 to 10.5 s, and the gap was 10.3 to 10.4 s. 4 of
the 10 streams were cut in every run.

**compose-proxy.** The same recreate with Caddy in front. The numbers are
the same. The only change is the cause: every failed request was a 502
from the proxy. A proxy in front of a single container does not save
anything during a recreate.

**swarm-rolling.** Two replicas, `docker service update --force`, all
defaults: one task at a time, old task stopped first. No plain request
failed in any run. 2 to 5 of the 10 streams were cut in every run. A
task gets 10 s to stop by default
([--stop-grace-period](https://docs.docker.com/reference/cli/docker/service/create/)),
and a stream with more than that left on a stopping task does not make
it. A probe that only sends plain requests calls this deploy clean.

**kamal-default.** `kamal deploy` with the default kamal-proxy settings.
Nothing failed and nothing was cut in any run. Kamal starts the new
container, switches the proxy to it and gives the old one 30 s to drain
(`--drain-timeout="30s"` is visible in the raw output), which is longer
than a 15 s stream.

**kubernetes-rolling.** Two replicas with a readiness probe, the default
rolling update, reached through a NodePort on a one-node kind cluster.
13 to 17 requests failed in every run, all as connection resets, inside
a gap of 0.5 s. No stream was cut. A pod gets 30 s to stop by default
([pod termination](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#pod-termination)).
`kubectl rollout status` returns as soon as the new pods are ready, which
is why the deploy shows as 1 s while old pods are still shutting down.

**kubernetes-rolling-delay.** The same with one change: a 5 s `preStop`
sleep, so the pod keeps serving for 5 s after it is told to stop. No
request failed and no stream was cut in any run.

**coolify.** Not measured, and not attempted. Coolify asks for at least
2 cores and 2 GB of memory for itself
([requirements](https://coolify.io/docs/get-started/installation)). The
share of the box available for this work was 3 GB in total, and that
would also have had to hold a nested Docker daemon, a registry, the
proxy and the app.

## Limits of these numbers

- One box and five runs per row. The brackets show the spread that was
  seen, not the spread that is possible.
- Everything runs on one machine, the probe included. There is no real
  network, no cloud load balancer and no second node.
- The demo server behaves well on SIGTERM. An app that exits at once, or
  one that ignores the signal, will give different numbers.
- Swarm, Kamal and Kubernetes each ran inside a container (docker:dind
  or kind), not on a host of their own.
- The rows are each tool's defaults against this one server. They are
  not a ranking of the tools.

## Reproduce

You need Docker with Compose, and Go 1.27 or newer. The Kubernetes rows
also need [kind](https://kind.sigs.k8s.io/) and kubectl on the PATH.
Each command builds what it needs, measures its rows and removes what it
started.

    setups/compose/run.sh      # compose-recreate, compose-proxy
    setups/swarm/run.sh        # swarm-rolling
    setups/kamal/run.sh        # kamal-default
    setups/kubernetes/run.sh   # kubernetes-rolling, kubernetes-rolling-delay
    results/table.sh           # print the table from results/raw/

Settings, all optional environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `PREFIX` | `deploydrop-` | name prefix for containers, networks and images |
| `PORT` | 41080 | port on 127.0.0.1 the setup is reached on |
| `RUNS` | 5 | runs per row |
| `QUIET` | 2.0 | wait until the 1-minute load average is below this |

The runs saved here used `PREFIX=ossb-deploydrop-` and port 41080 or
41081, so those names show up in the raw files. The first run of a setup
pulls its images, and the Kamal lab also builds the demo image inside
its own Docker daemon. On a slow line that takes a while.

Each raw file has a header (variant, run, date, deploy command, software
versions, load before), then the output of the deploy command, then the
deploydrop report, then the load after.
