# Changelog

This file records every notable change to the collector, in the
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format.

`scripts/release.sh` and the release workflow both require a `## [X.Y.Z]` section with a body for each release.
Keep link reference definitions (`[0.1.0]: https://...`) at the bottom of the file, because the first one
ends the section that the script and the workflow read.

## [Unreleased]

## [0.1.3] - 2026-12-29

### Added

- **A warning at startup when no forward key is set.** With a forward URL and no key, Otherlode refuses every payload.
- **A warning at startup for each variable that starts with `OTHERLODE_COLLECTOR_` and isn't a setting.** It names the variable.
- **A warning when the collector refuses an agent's token.** It logs one line at most once a minute for a wrong token, and one for a missing token, with the address that connected and never the token.
- **A line at startup when redaction is off.** The collector logged only that redaction was on.

### Changed

- **Every counter starts at 0.** A series appeared only with its first count, so Prometheus never saw that first increase, and an alert on it stayed silent.
- **An unknown variable with `REDACT` in its name stops startup.** One that starts with `OTHERLODE_` and isn't a setting was ignored, which could leave redaction off. Unset any such variable before you upgrade.

## [0.1.2] - 2026-12-22

### Added

- **What the Go agent sends.** The collector knows the platform that each payload names and the fields that describe Go code in a manifest or a static baseline, such as a Go class's kind and packages. Redaction keeps them, so a run that sends them is not marked as stripped. Upgrade the collector before the agent that sends them.

### Security

- **Go 1.26.12.** The binary and the image are built with it. It fixes two flaws in Go's HTTP client, which the collector forwards with: GO-2026-7049, where an `https://` proxy could read HTTPS requests to a host that the client also reached over plain HTTP, and GO-2026-7051, where a long, invalid host name uses a lot of CPU. Releases 0.1.0 and 0.1.1 were built with Go 1.26.11.

## [0.1.1] - 2026-11-24

### Added

- **The image on GitLab.** Each release is also published as `registry.gitlab.com/otherlodehq/otherlode-collector`, tagged `X.Y.Z`, `X.Y` and `latest`, and signed with cosign by the GitLab pipeline that built it. [Deploy the collector](https://otherlode.dev/docs/collector/deploy) shows how to check the signature.
- **The application's SBOM.** The collector knows the SBOM report that the agent sends with a manifest from its next release on: where the agent found the SBOM, its components with their scope, its dependency edges, and each dependency's match with a component. Redaction keeps these fields, so a run that sends them is not marked as stripped. The `received probe manifest` log line gains `sbom` and `sbom_components` when the manifest carries a report. Upgrade the collector before the agent that sends them.
- **Classes with nothing to probe.** The collector knows the classes with nothing to probe that the agent reports with a manifest from its next release on, and the references that the static baseline gives its unprobed classes. Redaction keeps them, so a run that sends them is not marked as stripped. The `received probe manifest` log line gains `nothing_to_probe_classes`, and the `received static baseline` line gains `unprobed_references_recorded`. Upgrade the collector before the agent that sends them.

### Changed

- **The Go module path is `go.otherlode.dev/collector`.** Code that imports `ingest` or `metrics` imports them from `go.otherlode.dev/collector/ingest` and `go.otherlode.dev/collector/metrics`. Install the binary with `go install go.otherlode.dev/collector/cmd/otherlode-collector@latest`. Version `0.1.0` stays under `github.com/otherlodehq/otherlode-collector`.

### Fixed

- **A client that disconnects while it waits for a decode slot** is counted as `canceled`, as documented. A disconnect at one moment of the wait was counted as `timeout`.

## [0.1.0] - 2026-11-13

The first release of the Otherlode collector, an optional service that receives what Otherlode agents send. It checks each payload, can redact it, and forwards it to Otherlode. It stores nothing. Docs: https://otherlode.dev/docs.

### Added

- **The image**, `ghcr.io/otherlodehq/otherlode-collector:0.1.0` (also `0.1` and `latest`), for `linux/amd64` and `linux/arm64`. It runs as non-root on a distroless base, listens on port 4319, and carries a build provenance attestation.
- **No queue.** It answers `202` only once Otherlode has stored a payload. When Otherlode is busy, down or unreachable it answers `429` or `503` with `Retry-After`, and the agent sends again. Any other `4xx` passes through. Without `OTHERLODE_COLLECTOR_FORWARD_URL` it only logs payloads.
- **Agent tokens.** It refuses to start without one unless you set `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH`. It re-reads a token file every 30 seconds.
- **Redaction.** It blanks string literals in branch conditions and case labels, all of them or those a pattern matches, and re-keys branch and site keys with a secret of at least 32 bytes. With redaction on it drops fields it doesn't know and marks the payload. Otherlode can refuse any payload that didn't pass through your redacting collector.
- **Checks and limits** on body size, element counts, request rate and concurrency, which it applies before it forwards a payload.
- **Monitoring** through `/healthz`, Prometheus metrics at `/metrics`, a `healthcheck` subcommand and JSON logs.
- **Configuration** through `OTHERLODE_COLLECTOR_*` environment variables. A value it can't use stops startup with an error that names the variable.
- **The `ingest` Go package**, with the collector's own `ingest.Handler` and the `ingest.Sink` interface your backend implements.

[Unreleased]: https://github.com/otherlodehq/otherlode-collector/compare/v0.1.3...HEAD
[0.1.3]: https://github.com/otherlodehq/otherlode-collector/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/otherlodehq/otherlode-collector/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/otherlodehq/otherlode-collector/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/otherlodehq/otherlode-collector/releases/tag/v0.1.0
