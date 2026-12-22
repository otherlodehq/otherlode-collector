# otherlode-collector

The collector is an optional service that you run between your
applications and [Otherlode](https://otherlode.dev), which finds code that
never runs in production. An Otherlode agent in each application counts
what runs and sends the counts over HTTP. The collector receives them,
can blank string literals and stamp an environment or a namespace on
them, and forwards them. It stores nothing.

[Add a collector](https://otherlode.dev/docs/collector/add) helps you
decide whether you need one.

## Run it

Each release has an image for `linux/amd64` and `linux/arm64`, at
`registry.gitlab.com/otherlodehq/otherlode-collector` and
`ghcr.io/otherlodehq/otherlode-collector`. This one accepts payloads from
agents that hold the token `s3cret`, and only logs them:

```
docker run --rm -p 4319:4319 \
  -e OTHERLODE_COLLECTOR_AUTH_TOKEN=s3cret \
  registry.gitlab.com/otherlodehq/otherlode-collector:latest
```

[Deploy the collector](https://otherlode.dev/docs/collector/deploy) shows
how to forward to Otherlode, run it on Kubernetes and put TLS in front.

To install the binary instead:

```
go install go.otherlode.dev/collector/cmd/otherlode-collector@latest
```

Release 0.1.0 has an older module path:
`github.com/otherlodehq/otherlode-collector/cmd/otherlode-collector@v0.1.0`.

## Docs

The docs are at
[otherlode.dev/docs/collector](https://otherlode.dev/docs/collector/how-it-works),
with a copy for each release. Their source is in [`docs/site`](docs/site).

- [Configuration](docs/site/configuration.md) lists every setting.
- [Blank out string literals](docs/site/redaction.md) covers redaction.
- [What the collector sends](docs/site/data-sent.md) lists what leaves your
  network.
- [Health checks, metrics and logs](docs/site/monitoring.md) lists every
  counter.
- [Troubleshooting](docs/site/troubleshooting.md) starts from a log line or
  a status.

[`CHANGELOG.md`](CHANGELOG.md) says what changed in each release. To report
a vulnerability, see [`SECURITY.md`](SECURITY.md).

## Run it from source

You need the Go version in [`go.mod`](go.mod). The collector doesn't start
without a token unless you opt out, which is fine on your own machine:

```
OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1 go run ./cmd/otherlode-collector
```

Point an agent's `exportUrl` at `http://localhost:4319`, or send a payload
by hand. This is an empty delta batch, for service `demo`, instance `i1`
and run `r1`:

```
printf '\x0a\x0e\x0a\x04demo\x1a\x02i1\x2a\x02r1' | curl -s -o /dev/null -w '%{http_code}\n' \
  -X POST http://localhost:4319/v1/otherlode/deltas \
  -H 'Content-Type: application/x-protobuf' --data-binary @-
```

It prints `202`, and the collector logs `received delta batch`.

To try forwarding, use a second collector as the backend. Leave the first
one running, start another that forwards to it, and send the payload to
port 4320. The first one logs it:

```
OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1 \
OTHERLODE_COLLECTOR_ADDR=:4320 \
OTHERLODE_COLLECTOR_FORWARD_URL=http://localhost:4319 \
go run ./cmd/otherlode-collector
```

## Build and test

```
go build ./...
gofmt -l .
go vet ./...
go test ./...
```

CI also runs `staticcheck` and `govulncheck`, at the versions in
[`ci.yml`](.github/workflows/ci.yml). `docker build -t otherlode-collector .`
builds the image.

## Find your way around

- `cmd/otherlode-collector` reads the settings and runs the HTTP server.
- `ingest` decodes and checks the four payloads, and hands each to a
  `Sink`.
- `internal/processor` holds the sinks that change a payload before they
  pass it on: environment, namespace and redaction.
- `internal/forward` is the sink that sends a payload to a backend.
- `internal/auth`, `internal/ratelimit` and `internal/tokenfile` guard the
  agent routes.
- `metrics` holds the counters.

`ingest` and `metrics` are public packages. A backend written in Go can use
the same `ingest.Handler` and implement `ingest.Sink` itself. Everything
else is internal.

### Pick up a schema change

The [agent's repository](https://github.com/otherlodehq/otherlode-agent)
owns the wire schema and publishes it to the
[Buf Schema Registry](https://buf.build/otherlode/otherlode), which
generates the Go bindings. This repository has no `.proto` file. Bump the
bindings with:

```
go get buf.build/gen/go/otherlode/otherlode/protocolbuffers/go@latest
```

Do that for every new field, because redaction drops a field that the
bindings don't know. The Go module proxy can serve an older `@latest` for a
while after a push. If you don't get the new schema, run the command again
with `GOPROXY=direct`.

## Licence

Apache-2.0. See [LICENSE](LICENSE).
