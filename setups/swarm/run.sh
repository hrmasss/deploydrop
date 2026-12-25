#!/bin/sh
# Docker Swarm, one node, two replicas, default rolling update.
# The swarm lives inside a docker:dind container, so the host's own
# Docker daemon is never put into swarm mode.
#   swarm-rolling  docker service update --force
. "$(dirname "$0")/../lib.sh"
build

node=${PREFIX}swarm
trap 'docker rm -fv "$node" >/dev/null' EXIT
docker run -d --privileged --name "$node" --memory 1g \
	-p "127.0.0.1:$PORT:8080" -e DOCKER_TLS_CERTDIR= docker:29-dind >/dev/null
until docker exec "$node" docker info >/dev/null 2>&1; do sleep 1; done

docker save "$IMAGE" | docker exec -i "$node" docker load
docker exec "$node" docker swarm init >/dev/null
docker exec "$node" docker service create --name demo --replicas 2 \
	--publish 8080:8080 "$IMAGE"

SOFTWARE="Docker $(docker exec "$node" docker version --format '{{.Server.Version}}') in docker:29-dind"
measure swarm-rolling docker exec "$node" docker service update --quiet --force demo
