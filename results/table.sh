#!/bin/sh
# Prints the results table from the saved runs in results/raw/.
# Each cell is the median over the runs, with the lowest and highest
# run in brackets.
cd "$(dirname "$0")/raw"

spread() {
	sort -n | awk '{ v[NR] = $1 } END { printf "%s (%s to %s)", v[int((NR + 1) / 2)], v[1], v[NR] }'
}

echo "| Variant | Runs | Requests failed | Longest gap, s | Streams cut, of 10 held | Deploy took, s | Load before |"
echo "|---|---|---|---|---|---|---|"
for variant in compose-recreate compose-proxy swarm-rolling kamal-default \
	kubernetes-rolling kubernetes-rolling-delay; do
	[ -d "$variant" ] || continue
	runs=$(ls "$variant"/run-*.txt | wc -l)
	failed=$(awk '/^requests/ { print $4 }' "$variant"/run-*.txt | spread)
	gap=$(sed -n 's/^requests.*longest gap \([0-9.]*\) s$/\1/p' "$variant"/run-*.txt | spread)
	cut=$(awk '/^streams/ { print $6 }' "$variant"/run-*.txt | spread)
	took=$(awk '/^command/ { print $5 }' "$variant"/run-*.txt | spread)
	load=$(awk '/^load .* before/ { print $2 }' "$variant"/run-*.txt | spread)
	echo "| $variant | $runs | $failed | $gap | $cut | $took | $load |"
done
echo "| coolify | 0 | not measured | | | | |"
