# Build from the repo root: docker build -f demo/Dockerfile -t deploydrop-demo .
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod ./
COPY demo ./demo
RUN CGO_ENABLED=0 go build -o /demo ./demo

FROM scratch
COPY --from=build /demo /demo
EXPOSE 8080
ENTRYPOINT ["/demo"]
