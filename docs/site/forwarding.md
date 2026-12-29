---
title: Forwarding
description: What an agent gets back for each payload the collector forwards, how long it can wait, what happens when Otherlode is slow or refuses one, and how the collector shuts down.
order: 40
---

The collector forwards each payload to Otherlode while the agent waits, and tells the agent what happened. It answers `202` only when Otherlode has answered `202`, so a payload that an agent sees accepted is one Otherlode has stored. The collector tries each payload once and keeps no queue. An agent that gets any other answer keeps its counts and sends them again at its next flush.

## Set the forward URL

Forwarding is on when you set a forward URL. Give the collector an ingest key to go with it, as [Send data to Otherlode](/docs/server/connect) describes:

```bash
OTHERLODE_COLLECTOR_FORWARD_URL=https://ingest.otherlode.dev
OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE=/run/secrets/forward-key
```

| Variable | Default | Meaning |
|---|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_URL` | None | Where to forward. Without it, the collector [only logs payloads](deploy#try-it-without-forwarding) |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN` | None | The [forward key](tokens#set-the-forward-key), sent as `Authorization: Bearer <key>` |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE` | None | A file that holds the forward key. Set this or the variable above, never both |
| `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT` | `8s` | How long to wait for Otherlode's answer. Must be below `9s` |
| `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS` | `32` | How many payloads can be on their way to Otherlode at one time |

The URL must be `http` or `https` and have a host. It can't have a user name, a password, a query or a fragment. It can have a path, and the collector adds the ingest path after it. With `https://gateway.example.com/otherlode`, a delta batch goes to `https://gateway.example.com/otherlode/v1/otherlode/deltas`.

The collector reads these settings at startup, and stops on one that isn't valid. [Troubleshooting](troubleshooting#the-forward-url-is-not-usable) lists the errors. Only the key file is read again while it runs.

Use `https` unless you control the whole network to the forward URL, because each request carries the key. With an `http` URL and a key, the collector logs this at startup:

```text
{"time":"...","level":"WARN","msg":"forward URL uses plain http; the backend auth token is sent unencrypted","url":"http://gateway.internal:8080"}
```

[What the collector sends](data-sent#the-request-it-sends) lists every header on a forwarded request.

## What the agent gets back

| Otherlode's answer | The agent gets |
|---|---|
| `202` | `202` |
| `429` | `429`, with Otherlode's `Retry-After` if it sent one |
| Another `4xx`, such as `401`, `403` or `413` | The same status |
| A `5xx` or a redirect | `503` with `Retry-After: 5` |
| A `2xx` other than `202` | `503` with `Retry-After: 5` |
| No answer in time, or no connection | `503` with `Retry-After: 5` |

The agent also gets a `503` with `Retry-After: 5` when the [forward limit](#the-forward-limit) is full, or when the collector is [shutting down](#shutdown). All these answers have an empty body.

The collector doesn't follow redirects, so set the final URL. Otherlode never answers with a `2xx` other than `202`. If you see one, the forward URL points at the wrong service, or a proxy is answering for Otherlode.

[What the agent sends](/docs/agent/data-sent#when-the-receiver-is-down-or-refuses-a-payload) describes how the agent tries again, and what is lost if its process stops first.

## Time limits

A request can take 9 seconds from the moment the collector starts to read it. The agent gives up on one after 10 seconds, so it always hears from the collector first. Within the 9 seconds:

- The request waits at most 1 second for a decode slot. After that the agent gets a `503` with `Retry-After: 1`. See [the decode cap](limits#decode-cap).
- It waits for Otherlode for `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT`, or for whatever is left of the 9 seconds if that is less.

If Otherlode is slow, each agent's flush takes that much longer. Lower the timeout to give agents their `503` sooner.

## The forward limit

At most `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS` payloads are on their way to Otherlode at one time. The rest wait, for up to the forward timeout or what is left of the 9 seconds. If none of the forwards finishes by then, the agent gets a `503` with `Retry-After: 5`, and the failure counts under the reason `busy`.

If you see `busy` while Otherlode answers quickly, raise the limit. Each payload on its way takes memory, so check the [worst case](limits#worst-case-memory) first. If Otherlode is slow, fix that before you raise anything.

A payload that waits here also holds its decode slot, so new requests can start to get the decode cap's `503` too. Raising `OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES` doesn't help with that.

## Failed forwards in the log and the counters

`otherlode_collector_forward_failed_total` counts every payload that Otherlode didn't store, with a `reason`. `otherlode_collector_forward_delivered_total` counts the ones it did. [Health checks, metrics and logs](monitoring#forwarding-counters) explains each reason.

The log has at most one line a minute for each payload type and cause. `unlogged_sink_failures` or `unlogged_sink_refusals` on the next line says how many failures in between got no line.

When Otherlode refuses a payload with a `4xx`, the line is a warning. If Otherlode named an error code, `backend_error` holds it:

```text
{"time":"...","level":"WARN","msg":"sink refused delta batch","error":"sink answered Unauthorized: backend returned 401 Unauthorized for service \"demo\" instance \"i1\"","status":401,"unlogged_sink_refusals":0,"backend_error":"unauthorized"}
```

Otherlode's troubleshooting page says [what each code means](/docs/server/troubleshooting#the-collector-logs-a-refused-payload).

Any other failure is an error, with the `reason` that the counter uses:

```text
{"time":"...","level":"ERROR","msg":"sink rejected delta batch","error":"backend returned 500 Internal Server Error for service \"demo\" instance \"i1\"","reason":"server_error","unlogged_sink_failures":0}
{"time":"...","level":"ERROR","msg":"sink rejected delta batch","error":"forward for service \"demo\" instance \"i1\": Post \"http://127.0.0.1:4400/v1/otherlode/deltas\": context deadline exceeded","reason":"timeout","unlogged_sink_failures":0}
```

A `2xx` other than `202` logs a line of its own as well, at most once a minute for each status:

```text
{"time":"...","level":"ERROR","msg":"backend answered 2xx other than 202, so the payload is not counted as stored; check OTHERLODE_COLLECTOR_FORWARD_URL","status":200,"path":"/v1/otherlode/deltas","owner":"service \"demo\" instance \"i1\"","unlogged_unexpected_statuses":0}
```

[Troubleshooting](troubleshooting#otherlode-did-not-store-a-payload) has the cause and fix for each reason. Otherlode can also store a payload and [say that it doesn't track the service or environment](troubleshooting#otherlode-stores-a-payload-but-does-not-track-it).

## Shutdown

On `SIGTERM` or `SIGINT`, the collector logs `shutting down` and stops taking connections. Requests already in progress have 10 seconds to finish, and the collector exits as soon as the last one has. A request that doesn't finish in time gets a `503`, and so does a new one that arrives on an open connection.

Give the container a stop timeout longer than 10 seconds, or the runtime may kill it first. Docker's default is exactly 10. Even then no counts are lost, because the agent sends again whatever it got no `202` for.

## Proxies

The collector uses `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY`, or their lowercase forms, when it forwards. Set them before it starts. It never uses a proxy for `localhost` or a loopback address.

If your proxy opens TLS connections and signs them with a certificate authority of your own, the collector logs `x509: certificate signed by unknown authority` and counts the forward as `transport`. Mount a PEM file that holds your authority's certificate and the public ones you need, and name it in `SSL_CERT_FILE`:

```bash
SSL_CERT_FILE=/etc/otherlode/ca-bundle.pem
```
