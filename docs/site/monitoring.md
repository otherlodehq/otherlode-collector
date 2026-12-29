---
title: Health checks, metrics and logs
description: Check that the collector is up, know which counters to alert on, and look up every counter on /metrics and every line in the log.
order: 80
---

`/healthz` says whether the collector is up, `/metrics` counts what it did with each payload, and the log says what went wrong. Neither route needs a token or has a rate limit.

## Check health

`GET /healthz` answers `200` with an empty body while the collector is running. It says nothing about Otherlode, so a collector that can't deliver a single payload still reports healthy. The [counters below](#choose-what-to-alert-on) tell you about that.

The image has no shell and no `curl`, but the collector can check itself:

```bash
docker exec <container> /otherlode-collector healthcheck
```

It exits with 0 if `/healthz` answered `200`. Otherwise it prints the error to standard error and exits with 1. An argument it doesn't know makes it exit with 2.

The command requests `/healthz` on the address in `OTHERLODE_COLLECTOR_ADDR`, so run it with the same value as the collector. If the address has no host, or has `0.0.0.0` or `[::]`, it asks `127.0.0.1`. It gives up after 2 seconds, and never goes through a proxy.

The image runs this command as its Docker health check, every 10 seconds, with a timeout of 3 seconds and a start period of 10. Docker marks the container unhealthy after three failures in a row. Kubernetes ignores an image's health check, so [set probes](deploy#run-it-on-kubernetes) there. If the check fails, see [Troubleshooting](troubleshooting#the-healthcheck-fails).

## Choose what to alert on

| Alert on | What it means |
|---|---|
| `otherlode_collector_forward_failed_total` rising for several minutes | Otherlode isn't storing payloads. The [`reason`](#forwarding-counters) says why. A single failure is normal, for example while Otherlode deploys. |
| `otherlode_collector_forward_delivered_total{payload="deltas"}` flat while agents run | Nothing reaches Otherlode. Every agent sends `deltas` at each flush, and the other three payloads mostly at startup, so a flat count of those is normal. |
| Any increase in `otherlode_collector_token_reload_failures_total` | A token file is broken, and the collector still uses the tokens it read before. |
| Any increase in `otherlode_collector_fields_stripped_total` | The collector is older than an agent, and Otherlode makes no claim from that agent's run. [Upgrade the collector](troubleshooting#the-collector-warns-that-it-dropped-fields-it-does-not-know). |
| `otherlode_collector_forward_notices_total` rising | Otherlode stores payloads from a service or environment that it [doesn't track](troubleshooting#otherlode-stores-a-payload-but-does-not-track-it), and makes no findings for it. |

Failed forwards lose nothing while your agents keep running, because each agent sends its counts again. Until they get through, Otherlode shows the service's counts as behind.

A rise in `otherlode_collector_auth_rejected_total` or `otherlode_collector_rate_limited_total` means that some client sends the wrong token, or too many requests. What is normal depends on your fleet.

These are the same alerts as Prometheus rules. Change the windows to suit your fleet:

```yaml
groups:
  - name: otherlode-collector
    rules:
      - alert: OtherlodeCollectorDown
        expr: absent(otherlode_collector_ingest_accepted_total)
        for: 5m
      - alert: OtherlodeForwardsFailing
        expr: sum by (reason) (increase(otherlode_collector_forward_failed_total[10m])) > 0
        for: 15m
      - alert: OtherlodeNothingDelivered
        expr: sum(increase(otherlode_collector_forward_delivered_total{payload="deltas"}[15m])) == 0
        for: 5m
      - alert: OtherlodeTokenFileBroken
        expr: sum by (file) (increase(otherlode_collector_token_reload_failures_total[10m])) > 0
      - alert: OtherlodeCollectorTooOld
        expr: sum(increase(otherlode_collector_fields_stripped_total[1h])) > 0
      - alert: OtherlodeNotTracked
        expr: sum by (notice) (increase(otherlode_collector_forward_notices_total[1h])) > 0
      - alert: OtherlodeAgentsRefused
        expr: sum(increase(otherlode_collector_auth_rejected_total[10m])) > 0
        for: 10m
```

`OtherlodeCollectorDown` fires when no collector reports at all. To catch one of several, alert on `up == 0` for your scrape job. `OtherlodeNothingDelivered` also fires when no agent is running, such as overnight for a service that you stop.

## Read the metrics

`GET /metrics` serves the counters in the Prometheus text format. They hold only counts, and nothing from your code or about your services.

Every metric is a counter that starts again at 0 when the collector restarts, so query it with `increase()` or `rate()`. Every series that the collector can count is there at 0 from the start, so an alert sees the first increase. Without a forward URL there are no forwarding counters, and a stamping or redaction counter is there only when its setting is on.

The `payload` label is `deltas`, `manifest`, `static_baseline` or `class_listing`.

### Ingest counters

These count what the collector answered your agents.

| Counter | Labels | Counts |
|---|---|---|
| `otherlode_collector_ingest_accepted_total` | `payload` | Payloads answered `202`. With a forward URL set, Otherlode has stored them. |
| `otherlode_collector_ingest_rejected_total` | `payload`, `reason` | Requests refused for one of the reasons below |
| `otherlode_collector_auth_rejected_total` | None | Requests answered `401` by the collector, for a missing or wrong token |
| `otherlode_collector_rate_limited_total` | None | Requests answered `429` by the collector, for going over [its rate limit](limits#rate-limit) |

The reasons for a rejected request:

| `reason` | Status | Cause |
|---|---|---|
| `content_type` | `415` | The body isn't `application/x-protobuf`, or is compressed |
| `too_large` | `413` | The body is over 16 MiB |
| `too_many_elements` | `413` | The payload is over its [element limit](limits#element-limit) |
| `read` | `400`, or none | The body stopped arriving, or took over 10 seconds |
| `malformed` | `400` | The body isn't valid protobuf |
| `invalid` | `400` | The payload [failed a check](troubleshooting#400) |
| `busy` | `503` | No [decode slot](limits#decode-cap) came free within 1 second |
| `timeout` | `503` | The body took over 9 seconds to arrive |
| `canceled` | `503` | The agent disconnected while it waited for a decode slot |
| `sink` | `503`, or Otherlode's `4xx` | Otherlode didn't store the payload. The forwarding counters say why. |

### Forwarding counters

These need a forward URL.

| Counter | Labels | Counts |
|---|---|---|
| `otherlode_collector_forward_delivered_total` | `payload` | Payloads that Otherlode stored |
| `otherlode_collector_forward_failed_total` | `payload`, `reason` | Payloads that Otherlode didn't store. Each also counts in `ingest_rejected_total` as `sink`. |
| `otherlode_collector_forward_notices_total` | `notice` | Notices that came with a stored payload. `notice` is `service-over-cap`, `environment-not-tracked`, or `unknown` for any other. |

The reasons for a failed forward fall into five groups. [Troubleshooting](troubleshooting#otherlode-did-not-store-a-payload) has the cause and fix for each.

| `reason` | What it points to |
|---|---|
| `server_error`, `timeout`, `transport` | Otherlode is down, slow or can't be reached. A redirect also counts as `server_error`. |
| `rejected`, `unexpected_status` | A setting is wrong, such as the forward URL, the forward key or the redaction secret. Sending again won't help. |
| `rate_limited`, `busy` | Too many payloads at once, for Otherlode's limit or for the collector's own |
| `canceled`, `shutting_down` | The agent disconnected, or the collector was stopping. Expect some at each restart. |
| `marshal`, `request` | A bug in the collector |

### Token counter

`otherlode_collector_token_reload_failures_total` counts the times that the collector [couldn't read a token file again](tokens#when-a-file-cannot-be-read), or found no usable token in it. The `file` label is `auth` for the agent token file and `forward` for the forward key file.

### Stamping and redaction counters

| Counter | Labels | Counts |
|---|---|---|
| `otherlode_collector_environment_mismatch_total` | `payload` | Payloads whose agent named [another environment](environment-and-namespace#watch-for-mismatches) than the collector's |
| `otherlode_collector_namespace_mismatch_total` | `payload` | The same, for the service namespace |
| `otherlode_collector_redacted_literals_total` | `payload`, only `manifest` or `static_baseline` | String literals blanked, which can be many in one payload |
| `otherlode_collector_redacted_case_keys_total` | `payload`, only `manifest` or `static_baseline` | [Case keys](redaction#case-keys-that-are-a-hash-code) removed |
| `otherlode_collector_fields_stripped_total` | `payload` | Payloads that lost a [field the collector doesn't know](redaction#fields-the-collector-does-not-know) |

## Read the logs

The collector writes one JSON object per line to standard output, with `time`, `level`, `msg` and the fields of the event:

```text
{"time":"...","level":"INFO","msg":"otherlode-collector listening","addr":":4319","version":"0.1.3"}
```

A line never holds a token, a secret or a string literal from your code. [What the collector logs](data-sent#what-the-collector-logs) lists what it can hold.

Set the level with [`OTHERLODE_COLLECTOR_LOG_LEVEL`](configuration#listening-and-logs). The default is `info`. Without a forward URL, the collector logs every payload at `info`, so set `warn` to quiet a busy one.

### Lines you may see at the default level

If the collector exits at startup, its last line is an `ERROR` that names the setting to fix. [Troubleshooting](troubleshooting#the-collector-does-not-start) lists those. The table has the other warnings and errors. Where a line says `delta batch`, it can also say `manifest`, `static baseline` or `class listing`.

| Level | `msg` | When, and how often |
|---|---|---|
| `WARN` | `OTHERLODE_COLLECTOR_FORWARD_URL not set; ingest payloads are only logged, not forwarded` | At startup |
| `WARN` | `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN and OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE not set; payloads are forwarded without a key` | At startup |
| `WARN` | `not a setting of the collector, so it has no effect; check the spelling` | At startup, once for each variable |
| `WARN` | `OTHERLODE_COLLECTOR_AUTH_TOKEN and OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE not set; ingest endpoints are unauthenticated` | At startup |
| `WARN` | `rate limiting disabled; ingest endpoints accept requests unthrottled` | At startup |
| `WARN` | `forward URL uses plain http; the backend auth token is sent unencrypted` | At startup |
| `WARN` | `refusing a request whose token is not an agent token` or `refusing a request with no bearer token` | At most once a minute for each. See [401](troubleshooting#401). |
| `WARN` | `rejecting malformed delta batch` | For each body that isn't valid protobuf. See [400](troubleshooting#400). |
| `WARN` | `rejecting invalid delta batch` | For each payload that fails a check. See [400](troubleshooting#400). |
| `WARN` | `refusing delta batch with too many elements` | For each payload over its element limit. See [413](troubleshooting#413). |
| `WARN` | `refusing delta batch: no decode slot came free` | At most once a minute. See [503](troubleshooting#503). |
| `WARN` | `refusing delta batch: the request used its time budget before decoding started` | At most once a minute. See [503](troubleshooting#503). |
| `WARN` | `sink refused delta batch` | Otherlode [answered with a `4xx`](troubleshooting#otherlode-did-not-store-a-payload). At most once a minute for each payload type and status. |
| `ERROR` | `sink rejected delta batch` | Any [other failed forward](troubleshooting#otherlode-did-not-store-a-payload). At most once a minute for each payload type and reason. |
| `ERROR` | `backend answered 2xx other than 202, so the payload is not counted as stored; check OTHERLODE_COLLECTOR_FORWARD_URL` | At most once a minute for each status |
| `WARN` | `backend stores the service's payloads but does not track the service, ...`, `backend stores the environment's payloads but does not track the environment, ...` or `backend sent a notice this collector does not know` | At most once an hour for each service and notice. See [Otherlode stores a payload but does not track it](troubleshooting#otherlode-stores-a-payload-but-does-not-track-it). |
| `WARN` | `dropped fields this collector does not know; ...` | Once for each run. See [the entry](troubleshooting#the-collector-warns-that-it-dropped-fields-it-does-not-know). |
| `WARN` | `agent environment does not match the collector's configured environment` or `agent namespace does not match the collector's configured namespace` | The first time a service sends a given value. Later ones log at `debug`. See [Watch for mismatches](environment-and-namespace#watch-for-mismatches). |
| `WARN` | `token file re-read failed; keeping the last good value` | Every 30 seconds while the file is broken. See [A token rotation has not taken effect](troubleshooting#a-token-rotation-has-not-taken-effect). |
| `ERROR` | `server stopped` or `graceful shutdown failed` | As the collector exits with code 1, because of an error or because requests didn't finish [within 10 seconds](forwarding#shutdown) |

At `info`, the collector also logs `otherlode-collector listening`, `shutting down`, `token file changed`, `token file re-read recovered`, and the environment, namespace and redaction settings it applies. With redaction off, it logs `redaction is off; string literals and branch keys pass through as the agent sent them`.
