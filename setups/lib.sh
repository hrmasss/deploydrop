# Shared by every setups/*/run.sh. Source it, do not run it.
#
# Settings, all optional:
#   PREFIX  name prefix for every container, network and image (deploydrop-)
#   PORT    port on 127.0.0.1 the setup is reached on (41080)
#   RUNS    how many times each variant is measured (5)
#   QUIET   wait until the 1-minute load average is below this (2.0)
set -eu

PREFIX=${PREFIX:-deploydrop-}
PORT=${PORT:-41080}
RUNS=${RUNS:-5}
QUIET=${QUIET:-2.0}
IMAGE=${PREFIX}demo
BASE=http://127.0.0.1:$PORT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
export PREFIX PORT IMAGE

# build makes the deploydrop binary and the demo image.
build() {
	(cd "$ROOT" && go build -o bin/deploydrop . && docker build -q -f demo/Dockerfile -t "$IMAGE" .)
}

# wait_up blocks until the plain endpoint answers.
wait_up() {
	for _ in $(seq 120); do
		curl -fsS -o /dev/null "$BASE/healthz" 2>/dev/null && return 0
		sleep 1
	done
	echo "nothing answers on $BASE/healthz" >&2
	return 1
}

# wait_quiet blocks until the box is quiet, for 10 minutes at most.
wait_quiet() {
	for _ in $(seq 120); do
		awk -v max="$QUIET" '{ exit !($1 < max) }' /proc/loadavg && return 0
		sleep 5
	done
}

# measure VARIANT COMMAND... runs the deploy command under deploydrop
# RUNS times and saves each run to results/raw/VARIANT/run-N.txt.
# Set SOFTWARE first: the versions of what is being measured.
measure() {
	variant=$1
	shift
	out=$ROOT/results/raw/$variant
	mkdir -p "$out"
	for i in $(seq "$RUNS"); do
		wait_up
		wait_quiet
		{
			echo "variant   $variant"
			echo "run       $i of $RUNS"
			echo "date      $(date -u +%Y-%m-%dT%H:%M:%SZ)"
			echo "deploy    $*"
			echo "software  $SOFTWARE"
			echo "load      $(cut -d' ' -f1-3 /proc/loadavg) before (1, 5, 15 min, $(nproc) cores)"
			# The demo's streams last 15 s. Opening the 10 streams over
			# 15 s puts them at evenly spread ages when the deploy starts.
			"$ROOT/bin/deploydrop" run --url "$BASE/healthz" --rate 20 \
				--stream-url "$BASE/stream" --streams 10 --before 15s -- "$@" 2>&1 || true
			echo "load      $(cut -d' ' -f1-3 /proc/loadavg) after"
		} | tee "$out/run-$i.txt"
		sleep 5 # let old containers finish exiting before the next run
	done
}
