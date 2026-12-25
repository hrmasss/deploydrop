# The Kamal CLI with the Docker client it shells out to. It follows
# Kamal's own Dockerfile, but installs the released gem.
FROM ruby:3.4-alpine
COPY --from=docker/buildx-bin /buildx /usr/libexec/docker/cli-plugins/docker-buildx
RUN apk add --no-cache build-base git docker-cli openssh-client-default openssl-dev yaml-dev \
 && gem install kamal --version 2.13.0 --no-document \
 && git config --global --add safe.directory '*'
WORKDIR /workdir
ENTRYPOINT ["kamal"]
