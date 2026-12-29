---
title: Deploy the collector
description: Run the collector's container image with an agent token and your ingest key, check that it is up, put a TLS proxy in front of it, and point your agents at it.
order: 10
---

The collector is one container image that you run between your agents and Otherlode. It's optional, and [Add a collector](add) says when you need one.

You need three secrets:

- An **agent token**, which you make up. Your agents send it to the collector.
- An **ingest key** from Otherlode, which the collector sends with everything it forwards. [Create an ingest key](/docs/server/connect#create-an-ingest-key) shows how to get one.
- A **redaction secret**, which you make up. The collector uses it when it [blanks string literals](redaction). Leave it out only if the text in your conditions may leave your network.

## Run the image

Make an agent token and a redaction secret, then start the collector. Put your ingest key in place of `<your ingest key>`:

```bash
TOKEN=$(openssl rand -hex 32)
REDACT_SECRET=$(openssl rand -hex 32)
docker run -d --name otherlode-collector \
	-p 4319:4319 \
	-e OTHERLODE_COLLECTOR_AUTH_TOKEN="$TOKEN" \
	-e OTHERLODE_COLLECTOR_FORWARD_URL=https://ingest.otherlode.dev \
	-e OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN="<your ingest key>" \
	-e OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS=true \
	-e OTHERLODE_COLLECTOR_REDACT_SECRET="$REDACT_SECRET" \
	ghcr.io/otherlodehq/otherlode-collector:latest
```

Keep both values. Every agent needs `TOKEN`, and every collector you run needs the same `REDACT_SECRET`. [Set and rotate tokens](tokens) shows how to use more than one token, and how to keep secrets in files instead of environment variables.

To send string literals as they are, leave out both `REDACT` lines. Decide before you connect your agents. Turning redaction on later starts new history for every branch, and Otherlode keeps the literals it already stored.

Every setting is an environment variable, and [Configuration](configuration) lists them all.

### The image

You can pull each release from either of two registries:

- `ghcr.io/otherlodehq/otherlode-collector`
- `registry.gitlab.com/otherlodehq/otherlode-collector`

Both have `linux/amd64` and `linux/arm64`. Each registry builds its own image from the same release tag, so their digests differ. GitHub's has no image for 0.1.1. The image runs as a non-root user, with the user ID 65532, and has no shell. It listens on port 4319 on every address, or on what you set in `OTHERLODE_COLLECTOR_ADDR`, whose default is `:4319`.

### Run it on Kubernetes

Create a Secret for the collector. Put your ingest key in place of `<your ingest key>`:

```bash
kubectl create secret generic otherlode-collector \
	--from-literal=agent-token="$(openssl rand -hex 32)" \
	--from-literal=redact-secret="$(openssl rand -hex 32)" \
	--from-literal=ingest-key="<your ingest key>"
```

Save this as `collector.yaml` and run `kubectl apply -f collector.yaml`:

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
      securityContext:
        runAsNonRoot: true
        runAsUser: 65532
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: collector
          image: ghcr.io/otherlodehq/otherlode-collector:latest
          ports:
            - containerPort: 4319
          env:
            - name: OTHERLODE_COLLECTOR_AUTH_TOKEN
              valueFrom:
                secretKeyRef:
                  name: otherlode-collector
                  key: agent-token
            - name: OTHERLODE_COLLECTOR_FORWARD_URL
              value: https://ingest.otherlode.dev
            - name: OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN
              valueFrom:
                secretKeyRef:
                  name: otherlode-collector
                  key: ingest-key
            - name: OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS
              value: "true"
            - name: OTHERLODE_COLLECTOR_REDACT_SECRET
              valueFrom:
                secretKeyRef:
                  name: otherlode-collector
                  key: redact-secret
            - name: OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES
              value: "2"
            - name: GOMEMLIMIT
              value: 900MiB
          resources:
            requests:
              cpu: 100m
              memory: 256Mi
            limits:
              memory: 1Gi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
          readinessProbe:
            httpGet:
              path: /healthz
              port: 4319
          livenessProbe:
            httpGet:
              path: /healthz
              port: 4319
---
apiVersion: v1
kind: Service
metadata:
  name: otherlode-collector
spec:
  selector:
    app: otherlode-collector
  ports:
    - port: 4319
      targetPort: 4319
```

[Rate and memory limits](limits#worst-case-memory) says how to size the memory for more decodes at a time. The collector stores nothing, so you can raise `replicas`. Each replica then applies the rate limit on its own.

Your services need the agent token but not the ingest key, so give them a Secret of their own:

```bash
kubectl create secret generic otherlode \
	--from-literal=token="$(kubectl get secret otherlode-collector -o jsonpath='{.data.agent-token}' | base64 -d)"
```

Then set these on each service's container. For a service in another namespace, create the Secret there, and put the collector's namespace after its name, as in `http://otherlode-collector.monitoring:4319`:

```yaml
env:
  - name: OTHERLODE_EXPORT_URL
    value: http://otherlode-collector:4319
  - name: OTHERLODE_AUTH_TOKEN
    valueFrom:
      secretKeyRef:
        name: otherlode
        key: token
```

[Attach the agent](/docs/agent/attach#docker-and-kubernetes) has the rest of the agent's settings.

The image has no shell, so a probe can't run a script. An exec probe that runs `/otherlode-collector healthcheck` works too.

## Confirm it is up

Request the health route. It answers `200` with an empty body:

```bash
curl -i http://localhost:4319/healthz
```

The log has a line with the address and the collector's version:

```text
{"time":"...","level":"INFO","msg":"otherlode-collector listening","addr":":4319","version":"..."}
```

If the container has exited, its last log line says which setting to fix. With no agent token, for example, it says:

```text
neither OTHERLODE_COLLECTOR_AUTH_TOKEN nor OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE is set; refusing to start without auth (set OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1 to run unauthenticated)
```

`OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1` makes the collector accept a payload from anyone who can reach it. Use it only on your own machine.

The health route says only that the collector is running. It doesn't check that Otherlode accepts your key. You see that once an agent sends something.

## Put a TLS proxy in front

The collector serves plain HTTP and has no TLS setting. If agents reach it over a network you don't control, put a reverse proxy, ingress or load balancer that terminates TLS in front of it, and give agents the `https://` address.

Without that, the agent token and every payload cross that network unencrypted. Payloads name your services, classes, methods and dependencies, and hold your string literals, since the collector blanks those only once they reach it. The agent logs a warning at startup when it sends a token over `http://` to a host other than its own.

Behind a proxy, every agent seems to come from one address, so they share one rate limit. Set the header that carries the real address, as [Rate and memory limits](limits) explains.

## Point agents at it

Set two agent options, then restart each service:

- [`exportUrl`](/docs/agent/configuration#exporturl) is the collector's address, for example `https://collector.example.com`.
- [`authToken`](/docs/agent/configuration#authtoken) is the agent token.

Then [confirm the service appears](/docs/server/connect#confirm-the-service-appears) in Otherlode. If an agent gets a `401` or can't connect, or Otherlode refuses what the collector sends, see [troubleshooting](troubleshooting).

## Try it without forwarding

To check that agents reach the collector before anything leaves your network, leave out `OTHERLODE_COLLECTOR_FORWARD_URL` and `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN`. The collector logs this at startup:

```text
{"time":"...","level":"WARN","msg":"OTHERLODE_COLLECTOR_FORWARD_URL not set; ingest payloads are only logged, not forwarded"}
```

It then accepts each payload, logs its service, run and sizes, and discards it. The lines start with `received delta batch`, `received probe manifest`, `received static baseline` or `received class listing`. [What the collector sends](data-sent#when-no-forward-url-is-set) lists their fields.

The agents count those payloads as delivered and don't send them again. So before you turn forwarding on, stop the services that reported to the collector, and start them again afterwards. A service that keeps running sends Otherlode counts for code it never named there. Otherlode then holds back its never-hit claims about the service until that run [expires](/docs/server/data-kept#what-otherlode-deletes-on-a-schedule).

## Run the latest release

Both registries tag each release `X.Y.Z`, `X.Y` and `latest`. A tag such as `0.1` follows the patch releases of that minor version, and `latest` follows every release.

Run the latest one, and upgrade the collector before the agents that send to it. With redaction on, a collector that is older than an agent drops the fields it doesn't know, and Otherlode then makes no claim from that agent's run. See [Run the latest collector](how-it-works#run-the-latest-collector).

### Upgrade the collector

The collector stores nothing, and an agent that gets no answer sends its counts again, so you can replace a running collector at any time. Read [the changelog](https://github.com/otherlodehq/otherlode-collector/blob/master/CHANGELOG.md) first.

In Docker, pull the image, remove the container and start it again with the same `docker run` command as before:

```bash
docker pull ghcr.io/otherlodehq/otherlode-collector:latest
docker rm -f otherlode-collector
```

Use the same tokens and the same redaction secret. A new redaction secret [starts new history](redaction#changing-the-secret-starts-new-history) for every branch.

In Kubernetes, a pod with the `latest` tag pulls the image each time it starts:

```bash
kubectl rollout restart deployment/otherlode-collector
```

If you name a version in `collector.yaml`, change it there and apply the file again. The `listening` line in the log then has the new `version`.

### Check where an image was built

The release pipeline signs every image it builds. To check that an image came from a release tag, run the command for its registry. Put the release you run in place of the version, in both places.

For the GitHub image, run `gh attestation verify`. It needs the GitHub CLI signed in to any GitHub account (`gh auth login`):

```bash
gh attestation verify oci://ghcr.io/otherlodehq/otherlode-collector:0.1.3 \
  --repo otherlodehq/otherlode-collector \
  --cert-identity https://github.com/otherlodehq/otherlode-collector/.github/workflows/release.yml@refs/tags/v0.1.3
```

For the GitLab image, run `cosign verify`. It needs [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 3.0 or later, and no account:

```bash
cosign verify registry.gitlab.com/otherlodehq/otherlode-collector:0.1.3 \
  --certificate-identity https://gitlab.com/otherlodehq/otherlode-collector//.gitlab-ci.yml@refs/tags/v0.1.3 \
  --certificate-oidc-issuer https://gitlab.com
```

Each command fails for an image that another pipeline or another ref built.

## Next steps

- [Set and rotate tokens](tokens) keeps the secrets in files and rotates them.
- [Blank out string literals](redaction) keeps literals from leaving your network.
- [Health checks, metrics and logs](monitoring) says what to watch.
