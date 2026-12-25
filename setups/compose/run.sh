#!/bin/sh
# Docker Compose on one host. The deploy is "recreate the app container".
#   compose-recreate  the container publishes the port itself
#   compose-proxy     Caddy stays up in front, only the app is recreated
. "$(dirname "$0")/../lib.sh"
cd "$(dirname "$0")"
build

plain="docker compose -p ${PREFIX}compose -f compose.yaml"
proxy="docker compose -p ${PREFIX}compose-proxy -f compose.proxy.yaml"
trap '$plain down; $proxy down' EXIT

SOFTWARE="Docker $(docker version --format '{{.Server.Version}}'), Compose $(docker compose version --short)"
$plain up -d
measure compose-recreate $plain up -d --force-recreate app
$plain down

SOFTWARE="$SOFTWARE, Caddy $(docker run --rm caddy:2 caddy version | cut -d' ' -f1)"
$proxy up -d
measure compose-proxy $proxy up -d --force-recreate app
