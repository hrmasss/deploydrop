#!/bin/sh
# Kamal with its defaults: one server, kamal-proxy in front of the app.
# Kamal needs a machine to ssh into, so the "server" here is a container
# running Docker and sshd. See lab.yaml.
#   kamal-default  kamal deploy
. "$(dirname "$0")/../lib.sh"
cd "$(dirname "$0")"
build

lab="docker compose -p ${PREFIX}kamal -f lab.yaml"
kamal="$lab run --rm -T kamal"
config="-c setups/kamal/deploy.yml"
trap '$lab down -v' EXIT

mkdir -p .keys
[ -f .keys/id ] || ssh-keygen -q -t ed25519 -N "" -C deploydrop-lab -f .keys/id
$lab up -d --build
until $lab exec -T server docker info >/dev/null 2>&1; do sleep 1; done
until $lab exec -T builder docker info >/dev/null 2>&1; do sleep 1; done

$kamal setup $config
SOFTWARE="Kamal $($kamal version), $($lab exec -T server docker ps --filter name=kamal-proxy --format '{{.Image}}')"
measure kamal-default $kamal deploy $config
