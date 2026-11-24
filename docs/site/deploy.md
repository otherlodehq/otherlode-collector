---
title: Deploy the collector
description: Run the container image with an agent token, put a TLS proxy in front of it, confirm it is up, try it with no forward URL, point agents at it, and forward to Otherlode.
order: 10
---

The collector is a single container image that sits between your agents and Otherlode. It's optional, and [Add a collector](add) says when you need one. It listens for the agents' pushes on port 4319, and it needs one setting to start: a token the agents send. This page takes you from pulling the image to a collector your agents report to.

## Run the image

Each release is published to two registries, and you can pull from either:

- `registry.gitlab.com/otherlodehq/otherlode-collector` on GitLab
- `ghcr.io/otherlodehq/otherlode-collector` on GitHub

Each registry's release pipeline builds its own image from the same release tag, so the two have different digests. The GitHub image of a release can appear later than the GitLab one. Both are built for `linux/amd64` and `linux/arm64`. The image runs as a non-root user from a distroless base with no shell, and it exposes port 4319. The examples on this page use the GitLab image. For the GitHub image, put `ghcr.io/otherlodehq/otherlode-collector` in its place.

Make a token for the agents to send, then start the collector with it:

```bash
TOKEN=$(openssl rand -hex 32)
docker run -d --name otherlode-collector \
	-p 4319:4319 \
	-e OTHERLODE_COLLECTOR_AUTH_TOKEN="$TOKEN" \
	registry.gitlab.com/otherlodehq/otherlode-collector:latest
```

Keep the value of `TOKEN`, because you set the same value on every agent. To list more than one token, separate them with commas. [Set and rotate tokens](tokens) covers lists, token files and rotation.

The collector refuses to start with no token. It logs this error and exits with code 1:

```text
neither OTHERLODE_COLLECTOR_AUTH_TOKEN nor OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE is set; refusing to start without auth (set OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1 to run unauthenticated)
```

`OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1` lets it start with no token, and the collector then accepts a push from anyone who can reach it. Use that only on your own machine.

The collector listens on `:4319` unless you set `OTHERLODE_COLLECTOR_ADDR`. Every setting is an environment variable, listed in [the configuration](configuration).

### Run it on Kubernetes

This Deployment keeps the token in a Secret and probes `/healthz` over HTTP. The image has no shell, so a probe cannot run a script. A probe that runs `/otherlode-collector healthcheck` as an exec works too.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: otherlode-collector
spec:
  replicas: 1
  selector:
    matchLabels:
      app: otherlode-collector
  template:
    metadata:
      labels:
        app: otherlode-collector
    spec:
      containers:
        - name: collector
          image: registry.gitlab.com/otherlodehq/otherlode-collector:latest
          ports:
            - containerPort: 4319
          env:
            - name: OTHERLODE_COLLECTOR_AUTH_TOKEN
              valueFrom:
                secretKeyRef:
                  name: otherlode-collector
                  key: agent-token
          readinessProbe:
            httpGet:
              path: /healthz
              port: 4319
          livenessProbe:
            httpGet:
              path: /healthz
              port: 4319
```

Put a Service in front of it on port 4319. Agents in the cluster then use the Service's address as their `exportUrl`.

## Put a TLS proxy in front

The collector serves plain HTTP and has no TLS setting. For any network you do not control, terminate TLS in a reverse proxy, ingress or load balancer in front of it, and give agents the `https://` address.

Without that, everything an agent sends crosses the network unencrypted. That includes the agent token in the `Authorization` header and every payload, which names your service, its classes and methods, and its dependencies. The agent logs a warning at startup when it sends a token over `http://`.

The collector reads the client address for its per-address rate limit. Behind a proxy, every agent can look like one address until you tell the collector which header carries the real one. [Rate and memory limits](limits) explains the header and when to trust it.

## Confirm it is up

Request the health route. It answers `200` with an empty body:

```bash
curl -i http://localhost:4319/healthz
```

At the default `info` log level the collector also writes one JSON line to standard output when it starts listening. The `addr` field is the listen address and `version` is the collector's version:

```text
{"time":"...","level":"INFO","msg":"otherlode-collector listening","addr":":4319","version":"..."}
```

The image runs the same check itself. Its `HEALTHCHECK` runs `/otherlode-collector healthcheck` every 10 seconds, after a 10 second start period, and `docker ps` shows the result. [Health checks, metrics and logs](monitoring) covers the subcommand.

## Try it with no forward URL

With no `OTHERLODE_COLLECTOR_FORWARD_URL`, the collector starts, accepts agent pushes, and forwards nothing. For each push it logs one `INFO` line with the service, the run, and the size of each list in the payload. It does not log the payload itself. The lines are `received delta batch`, `received probe manifest`, `received static baseline` and `received class listing`.

At startup it also logs this warning:

```text
{"time":"...","level":"WARN","msg":"OTHERLODE_COLLECTOR_FORWARD_URL not set; ingest payloads are only logged, not forwarded"}
```

Use this mode to check that your agents reach the collector before you connect it to Otherlode. Nothing leaves your network in this mode, and nothing arrives at Otherlode.

## Point agents at it

Set two agent options. [`exportUrl`](/docs/agent/configuration#exporturl) is the collector's address, for example `https://collector.example.com`. [`authToken`](/docs/agent/configuration#authtoken) is one of the tokens you gave the collector. Restart each service for the new options to apply.

If an agent gets a `401` or cannot connect, see [troubleshooting](troubleshooting).

## Forward to Otherlode

To send what the collector receives on to Otherlode, set `OTHERLODE_COLLECTOR_FORWARD_URL` and `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN` as [Send data to Otherlode](/docs/server/connect) describes. Restart the collector. The startup warning above no longer appears. [Forwarding](forwarding) describes what happens to each push after the collector accepts it, and [set and rotate tokens](tokens) covers changing the forward key.

## Run the latest release

Run the latest collector. [How the collector works](how-it-works) explains why. Both registries tag each release image `X.Y.Z`, `X.Y` and `latest`. A tag such as `0.1` follows the patch releases of that minor version. `latest` follows every release.

Upgrade the collector before the agents that send to it. A collector with a blanking setting on drops the fields its release does not know, and Otherlode then makes no claim from that run.

### Check where an image was built

Every release image is signed by the release pipeline that built it. To check that an image came from a release tag, run the command for its registry. Use the `X.Y.Z` tag of the release you run, and its `vX.Y.Z` tag in the identity.

For the GitHub image, run `gh attestation verify`. It needs the GitHub CLI signed in to any GitHub account (`gh auth login`):

```bash
gh attestation verify oci://ghcr.io/otherlodehq/otherlode-collector:0.1.1 \
  --repo otherlodehq/otherlode-collector \
  --cert-identity https://github.com/otherlodehq/otherlode-collector/.github/workflows/release.yml@refs/tags/v0.1.1
```

For the GitLab image, run `cosign verify`. It needs [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 3.0 or later, and no account:

```bash
cosign verify registry.gitlab.com/otherlodehq/otherlode-collector:0.1.1 \
  --certificate-identity https://gitlab.com/otherlodehq/otherlode-collector//.gitlab-ci.yml@refs/tags/v0.1.1 \
  --certificate-oidc-issuer https://gitlab.com
```

Each command fails for an image that another pipeline or another ref built.

## Next steps

- [Configuration](configuration) lists every setting.
- [Set and rotate tokens](tokens) covers token files and rotation.
- [Rate and memory limits](limits) covers the rate limit and the client address header.
- [Health checks, metrics and logs](monitoring) covers what to watch.
- [Blank out string literals](redaction) covers blanking literals before payloads leave your network, and the secret that blanking needs.
