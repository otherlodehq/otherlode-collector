---
title: Troubleshooting
description: Look up a collector log line, an error status an agent got, or a symptom such as missing data or a failing healthcheck, and find the cause and the fix.
order: 110
---

Search this page for the text of the log line you have, or for the status your agent got. The collector writes its log to standard output, one JSON object per line, and `msg` holds the message:

```text
{"time":"2026-10-10T16:31:59.20978+01:00","level":"ERROR","msg":"OTHERLODE_COLLECTOR_AUTH_TOKEN and OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE are both set; set one"}
```

Some text below varies from case to case, such as a path, a number or the name of a payload. Where a line says `delta batch`, it can also say `manifest`, `static baseline` or `class listing`.

If agents reach the collector but nothing shows up in Otherlode, check the log for a [failed forward](#otherlode-did-not-store-a-payload), and then for the [startup warning](#warnings-at-startup) that no forward URL is set.

## The collector does not start

The collector stops at the first setting it can't use, logs one `ERROR` line about it and exits with code 1. After you fix that one, the next start can stop at another. [Configuration](configuration) lists what each setting accepts.

### No agent token is set

```text
neither OTHERLODE_COLLECTOR_AUTH_TOKEN nor OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE is set; refusing to start without auth (set OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1 to run unauthenticated)
```

[Set an agent token](tokens#set-the-agent-token). Use the opt-out only on your own machine, because it lets anyone who can reach the port send payloads under your ingest key.

### The agent token settings are wrong

| Log line | Fix |
|---|---|
| `OTHERLODE_COLLECTOR_AUTH_TOKEN and OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE are both set; set one` | Unset one of the two. |
| `OTHERLODE_COLLECTOR_AUTH_TOKEN: entry 2 of 3 is empty` | Remove the empty entry from the list. It comes from a doubled or trailing comma, as in `a,,b`. |
| `OTHERLODE_COLLECTOR_AUTH_TOKEN: the list holds the redaction secret, which equals an agent auth token that every agent holds; use a secret of its own` | Make a separate [redaction secret](redaction#set-the-secret). A token file gives the same line, with `the file holds`. |
| `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH: strconv.ParseBool: parsing "yes": invalid syntax` | Use `true` or `1`, or unset it. A bad value stops the collector even when a token is set. |

### A token, key or secret file is not usable

These lines start with the name of the variable that holds the path: `OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE`, `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE` or `OTHERLODE_COLLECTOR_REDACT_SECRET_FILE`.

| The line ends with | Fix |
|---|---|
| `open /run/secrets/agent-tokens: no such file or directory` | The path doesn't exist inside the container. Check the volume or secret mount. |
| `open /run/secrets/agent-tokens: permission denied` | The image runs as a non-root user. Let that user read the file. |
| `/run/secrets/agent-tokens is not a regular file` | The path leads to a directory or a pipe. Point it at the file. |
| `/run/secrets/agent-tokens is larger than 1048576 bytes` | The file is over 1 MiB, so it is probably the wrong one. |
| `/run/secrets/agent-tokens: no token found` | The agent token file is empty, or holds only blank lines and `#` comments. Add a token. |
| `/run/secrets/forward-key: found 2 tokens, want exactly one` | A forward key file and a secret file must hold exactly one. An empty file gives `found 0 tokens`. |

The collector doesn't start with a broken token file even when `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH` is on.

### The forward URL is not usable

These lines start with `OTHERLODE_COLLECTOR_FORWARD_URL:`. For Otherlode, the URL is `https://ingest.otherlode.dev`.

| The line ends with | Fix |
|---|---|
| `forward URL "collector.example.com": scheme must be http or https` | Add `https://` in front. |
| `forward URL "https://": missing host` | Add the host. |
| `forward URL "https://example.com:abc": invalid port ":abc" after host` | Correct the port. Other text that isn't a URL gets a line like this too, with its own reason at the end. |
| `forward URL must not contain user info` | Remove `user:password@`, and [set the forward key](tokens#set-the-forward-key) instead. |
| `forward URL must not contain a query` | Remove everything from `?`. |
| `forward URL must not contain a fragment` | Remove everything from `#`. |
| `forward URL: cannot parse` | The value holds an `@` and isn't a URL. The line doesn't quote it, in case it holds a password. |

### The forward key settings are wrong

| Log line | Fix |
|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN or OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE is set but OTHERLODE_COLLECTOR_FORWARD_URL is empty; set OTHERLODE_COLLECTOR_FORWARD_URL or unset the key variable` | Set the forward URL, or unset the key to run without forwarding. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN and OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE are both set; set one` | Unset one of the two. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN holds only spaces` | Set the key, or unset the variable. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN: the key holds a control character at byte 12` | There is a tab, newline or other control character inside the key. Copy the key again. A key file gives the same line, with its path. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN: the value is the redaction secret, which equals the forward key that the backend holds; use a secret of its own` | Make a separate [redaction secret](redaction#set-the-secret). A key file gives the same line, with `the file holds`. |

### A number, a duration or a switch does not parse

| Log line | Fix |
|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT: time: missing unit in duration "10"` | Add a unit, as in `5s`. |
| `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT: time: invalid duration "abc"` | Use a duration such as `5s` or `500ms`. |
| `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT is 9s, which is not below the 9s time budget of one request; set it lower` | Use less than `9s`. The default is `8s`. |
| `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS must be positive` | Use a value above 0. `OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES` and `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT` give the same line. |
| `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS: strconv.Atoi: parsing "many": invalid syntax` | Use a whole number, with no spaces or unit. The other whole-number settings give the same line. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_RPS: strconv.ParseFloat: parsing "fast": invalid syntax` | Use a number. `0` turns the limit off. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_RPS must not be negative` or `must be a finite number` | Use 0 or more. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_BURST must be positive when rate limiting is enabled` | Use 1 or more, or set the rate to `0`. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_IPV6_PREFIX must be from 1 to 128` | Use a whole number from 1 to 128. |
| `OTHERLODE_COLLECTOR_LOG_LEVEL: slog: level string "warning": unknown name` | Use `debug`, `info`, `warn` or `error`. |

### The environment, namespace or redaction settings are wrong

The first four lines are the same for `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE`, under its own name.

| Log line | Fix |
|---|---|
| `OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION is set but OTHERLODE_COLLECTOR_ENVIRONMENT is empty; set OTHERLODE_COLLECTOR_ENVIRONMENT or unset OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION` | Set the environment, or unset the action. |
| `OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION: invalid action "replace": must be "insert" or "upsert"` | Use `insert` or `upsert`, in any letter case. |
| `OTHERLODE_COLLECTOR_ENVIRONMENT is not valid UTF-8` | Type the value again as UTF-8. |
| `OTHERLODE_COLLECTOR_ENVIRONMENT is 2000 bytes, over the 1024-byte limit` | Use a shorter value. |
| `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE is "..", which no URL path can name` | Pick a namespace other than `.` and `..`. |
| ``OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES line 2: error parsing regexp: missing closing ): `(oops` `` | Fix the pattern on that line. Lines count from 1, blank ones included. |
| `OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS: strconv.ParseBool: parsing "yes": invalid syntax` | Use `true` or `false`. |
| `OTHERLODE_COLLECTOR_REDACT_LITERALS is not a setting of the collector; refusing to start, since a misspelled redaction setting would leave redaction off or incomplete` | Correct the name, or unset the variable. [Configuration](configuration#redaction) lists the redaction settings. |

### The redaction secret is missing or unusable

[Set the secret](redaction#set-the-secret) has the rules for the secret. No log line quotes it.

| Log line | Fix |
|---|---|
| `redaction is on but neither OTHERLODE_COLLECTOR_REDACT_SECRET nor OTHERLODE_COLLECTOR_REDACT_SECRET_FILE is set; refusing to start, since plain branch and site keys let anyone who holds them test guesses at a redacted literal` | Set one of the two, to the secret that your tenant's other collectors use. If this is the first collector, make one with `openssl rand -hex 32`. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET or OTHERLODE_COLLECTOR_REDACT_SECRET_FILE is set but redaction is off; set OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES or OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS, or unset the secret variable` | Turn redaction on, or unset the secret. `OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS=false` counts as off. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET and OTHERLODE_COLLECTOR_REDACT_SECRET_FILE are both set; set one` | Unset one of the two. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET: the secret is 5 bytes, want at least 32` | Use a longer secret. A secret file gives the same line under its own variable. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET: the secret holds a control character at byte 16` | Remove the tab, newline or other control character. A secret file gives the same line under its own variable. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET holds only spaces` | Set the secret, or unset the variable. |

If the line says that a token or a key holds the redaction secret, see [the agent token settings](#the-agent-token-settings-are-wrong) or [the forward key settings](#the-forward-key-settings-are-wrong).

### The collector cannot listen

These lines start with `OTHERLODE_COLLECTOR_ADDR:`.

| The line ends with | Fix |
|---|---|
| `listen tcp :4319: bind: address already in use` | Stop the process that has the port, or pick another port. |
| `listen tcp :80: bind: permission denied` | The image runs as a non-root user, which may not be allowed a port below 1024. Use a higher port, and map the low one to it. |
| `listen tcp: address collector: missing port in address` | Write `host:port` or `:port`. |
| `listen tcp: address 99999: invalid port` | Use a port up to 65535. |

## Warnings at startup

The collector runs after these, though perhaps not the way you meant.

| Log line | What it means |
|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_URL not set; ingest payloads are only logged, not forwarded` | Agents get a `202` for payloads that go nowhere. [Set the forward URL](forwarding#set-the-forward-url). If agents already reported to this collector, stop their services first and start them again afterwards, as [Try it without forwarding](deploy#try-it-without-forwarding) explains. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN and OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE not set; payloads are forwarded without a key` | Otherlode refuses every payload with a `401`. [Set the forward key](tokens#set-the-forward-key). |
| `not a setting of the collector, so it has no effect; check the spelling` | `variable` names a variable that starts with `OTHERLODE_COLLECTOR_` and isn't in [Configuration](configuration). Correct the name, or unset it. |
| `OTHERLODE_COLLECTOR_AUTH_TOKEN and OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE not set; ingest endpoints are unauthenticated` | Anyone who can reach the collector can send it payloads. [Set an agent token](tokens#set-the-agent-token) anywhere but on your own machine. |
| `forward URL uses plain http; the backend auth token is sent unencrypted` | Use an `https://` forward URL, unless you control the network all the way there. |
| `rate limiting disabled; ingest endpoints accept requests unthrottled` | `OTHERLODE_COLLECTOR_RATE_LIMIT_RPS` is `0`. |

## An agent gets an error status

An error can come from the collector, from Otherlode through the collector, or from a proxy in between. Look in the collector's log first:

- With a line that starts `sink refused` or `sink rejected`, the payload reached the collector and Otherlode didn't store it. Go to [Otherlode did not store a payload](#otherlode-did-not-store-a-payload). The collector's answer has an empty body.
- Otherwise the collector refused the request itself, and the entries below apply. Each gives the body that the collector sends. If the body you see is something else, a proxy in front of the collector sent it.

The collector checks the rate limit first, then the token, then the path and the method, and the payload last. So a wrong token gets a `401` even on a wrong path, and once you fix it you can still get a `404`.

The collector logs nothing when it refuses a request with a `404`, `405`, `415` or `429`, or because the body is too large. To see those, look at the [ingest counters](monitoring#ingest-counters).

The agent's page says [what the agent logs and does](/docs/agent/troubleshooting#otherlode-or-the-collector-answers-with-a-status) for each status.

### 400

The collector could read the request but not use the payload. The body and the log line both say why, as in `invalid delta batch: resource.service_name is empty`.

| Reason | Cause and fix |
|---|---|
| `malformed delta batch` | The body isn't valid protobuf. A proxy changed it, or something other than an agent sent it. |
| `failed to read body` | The connection broke before the whole body arrived. The collector logs nothing for this. |
| `deltas[3].first_seen_at is out of range` | A time in the payload is before 1970 or after the year 9999. Check the clock on the agent's host. Other lists and times give the same message under their own names. |

An agent never sends a payload with one of the faults below, since it ignores a name or an ID that the collector would refuse. If you see one, find out what else sends to the collector:

- `missing resource`
- `resource.service_name is empty`, `resource.service_instance_id is empty` or `resource.run_id is empty`
- `resource.service_name is ".", which no URL path can name`. The collector refuses `.` and `..`, also for `resource.service_namespace`.
- `resource.service_instance_id is 5000 bytes, over the 1024-byte limit` or `resource.service_name holds a NUL byte`. Both checks cover `service_name`, `service_version`, `service_instance_id`, `environment`, `run_id`, `service_namespace` and `agent_version`.
- `classes_failed_to_initialize[0].reason is not set`
- `dependencies[0].identities is empty`
- `scanned_at is not set`, `listed_at is not set`, `chunk_count must be at least 1`, `chunk_index is negative` or `chunk_index is out of range for chunk_count`

### 401

The body is `unauthorized`, with the header `WWW-Authenticate: Bearer realm="otherlode-collector"`. The agent sent no token, or one that the collector doesn't accept. At most once a minute for each of the two, the collector logs `refusing a request with no bearer token` or `refusing a request whose token is not an agent token`:

```text
{"time":"...","level":"WARN","msg":"refusing a request whose token is not an agent token","remote_addr":"10.1.2.3:51234","unlogged_refusals":0}
```

`remote_addr` is the address that connected, so behind a proxy it is the proxy's. `unlogged_refusals` counts the ones since the last line that got none.

1. Check that the agent's [`authToken`](/docs/agent/configuration#authtoken) is on the collector's list, letter for letter.
2. If you just changed the token, see [A token rotation has not taken effect](#a-token-rotation-has-not-taken-effect).
3. Try the token yourself from the agent's host:

	```bash
	curl -i -X POST -H "Authorization: Bearer $TOKEN" \
	  -H "Content-Type: application/x-protobuf" \
	  http://collector:4319/v1/otherlode/deltas
	```

	A `400` with `invalid delta batch: missing resource` means that the collector accepted the token.

### 404

The body is `404 page not found`. The collector serves four paths to agents, and a prefix or a trailing slash makes any of them a `404`:

- `/v1/otherlode/deltas`
- `/v1/otherlode/manifest`
- `/v1/otherlode/static-baseline`
- `/v1/otherlode/class-listing`

The usual cause is a path in the agent's [`exportUrl`](/docs/agent/configuration#exporturl). The agent adds the paths above after it, so `https://gateway.example.com/otherlode` posts to `/otherlode/v1/otherlode/deltas`. Remove the path from `exportUrl`, or have your proxy strip it.

### 405

The body is `Method Not Allowed`, with an `Allow` header. The four agent paths take only `POST`, and an agent sends nothing else, so look for a proxy that changes the method. `/healthz` and `/metrics` take only `GET` and `HEAD`.

### 413

- **`request body too large`**: the body is over 16 MiB.
- **`payload has too many elements`**: the payload is over the [element limit](limits#element-limit) for its kind. The collector also logs a warning, such as `refusing manifest with too many elements`, with the `limit` and the body's size in `bytes`.

Both limits are fixed. An agent [keeps its payloads below them](/docs/agent/data-sent#chunk-caps), so check what else sends to the collector. With any other body, the `413` comes from a proxy in front of the collector. Let it pass requests of at least 16 MiB.

### 415

- **`unsupported content encoding`**: something compressed the body, and the collector doesn't decompress. Turn off request compression in your proxy for these paths.
- **`unsupported content type`**: the `Content-Type` isn't `application/x-protobuf`. Something other than an agent sent the request.

### 429

The body is `rate limit exceeded`. One client address went over the collector's [rate limit](limits#rate-limit).

An agent alone rarely does that. If many agents get a `429` together, they probably [share one address behind a proxy](#all-agents-share-one-rate-limit-behind-a-proxy). If it happens when many instances start at once behind one address, raise `OTHERLODE_COLLECTOR_RATE_LIMIT_BURST`.

### 503

The collector was too busy, or the request too slow. These have an empty body and `Retry-After: 1`, and the log says which it was, at most once a minute for each:

| Log line | Cause and fix |
|---|---|
| `refusing delta batch: no decode slot came free` | Too many payloads arrived at once, or slow forwards hold the decode slots. If `otherlode_collector_forward_failed_total{reason="timeout"}` rises too, fix the route to Otherlode first. Otherwise raise [`OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES`](limits#decode-cap), or give the collector more CPU and memory. `unlogged_busy_refusals` counts the refusals since the last such line. |
| `refusing delta batch: the request used its time budget before decoding started` | The body took over 9 seconds to arrive, which is the `budget` on the line. Check the network between the agent and the collector. `unlogged_timeout_refusals` counts the refusals since the last such line. After 10 seconds the collector closes the connection without an answer or a log line. |

An agent also gets a `503` when Otherlode [didn't store its payload](#otherlode-did-not-store-a-payload), which has `Retry-After: 5`.

## Otherlode did not store a payload

The collector tries each payload once. If Otherlode doesn't store it, the collector logs a line, adds one to `otherlode_collector_forward_failed_total`, and passes the error on to the agent. The agent keeps its counts and sends them again at its next flush, so nothing is lost while its process runs. Until then, Otherlode shows the service's counts as behind.

There are two kinds of line. Each appears at most once a minute for each payload type and cause, and `unlogged_sink_refusals` or `unlogged_sink_failures` counts the ones in between.

### sink refused

Otherlode answered with a `4xx`, and the agent gets the same status:

```text
{"time":"...","level":"WARN","msg":"sink refused delta batch","error":"sink answered Unauthorized: backend returned 401 Unauthorized for service \"demo\" instance \"i1\"","status":401,"unlogged_sink_refusals":0,"backend_error":"unauthorized"}
```

`error` names the service and the instance. `backend_error` holds the error code from Otherlode's answer, if it had one.

| `status` | `backend_error` | Cause and fix |
|---|---|---|
| `401` | `unauthorized` | Otherlode doesn't accept the forward key. It is missing, wrong, revoked or expired. [Set a working ingest key](tokens#set-the-forward-key). |
| `403` | `this route needs an ingest key` | The key is a `read` key. Use an `ingest` key. |
| `403` | `redaction_required` | Your tenant [requires redaction](/docs/server/require-redaction), and this collector has it off. [Turn redaction on](redaction#turn-redaction-on) with your tenant's secret. |
| `403` | `redaction_secret_mismatch` | This collector's redaction secret isn't your tenant's. Compare the `secret_fingerprint` it logs at startup with another collector's, and set the same secret. |
| `404` | None | The forward URL is wrong. For Otherlode, it is `https://ingest.otherlode.dev`, with no path. |
| `429` | None | You are over [Otherlode's ingest limit](/docs/server/connect#the-ingest-limit). The agent sends again at its next flush. |

Otherlode refuses every payload with the same `401`, `403` or `404` until you fix the setting. Restart the collector afterwards, unless you replaced the key in its file. Otherlode's page has [the detail on every answer](/docs/server/troubleshooting#the-collector-logs-a-refused-payload), including `400` and `413`.

After a `400` or `422` for a static baseline or class listing, the agent [doesn't send the rest of it](/docs/agent/data-sent#after-a-failed-send) until its process restarts.

### sink rejected

Anything else went wrong, and the agent gets a `503` with `Retry-After: 5`:

```text
{"time":"...","level":"ERROR","msg":"sink rejected delta batch","error":"backend returned 503 Service Unavailable for service \"demo\" instance \"i1\"","reason":"server_error","unlogged_sink_failures":0}
```

`error` holds Otherlode's status or the network error. `reason` is also a label on the counter:

| `reason` | Cause and fix |
|---|---|
| `server_error` | Otherlode answered with a `5xx` or a redirect. A `5xx` normally clears by itself. If it doesn't, email [support@otherlode.dev](mailto:support@otherlode.dev). The collector doesn't follow redirects, so for a `3xx` set the forward URL to the final address. |
| `timeout` | Otherlode didn't answer within `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT`, 8 seconds by default. Check the route from the collector to Otherlode, including `HTTPS_PROXY` and `NO_PROXY`. |
| `transport` | The connection failed, for example on a DNS lookup, a refused connection or a TLS error. Check the forward URL and the route. |
| `unexpected_status` | Something answered with a `2xx` that isn't `202`, which Otherlode never does. The forward URL points at the wrong service, or a proxy answers for Otherlode. The log also has `backend answered 2xx other than 202, so the payload is not counted as stored; check OTHERLODE_COLLECTOR_FORWARD_URL`, with the `status`. |
| `busy` | The [forward limit](forwarding#the-forward-limit) was full, and no forward finished in time. If Otherlode is slow, fix that first. If it answers quickly, raise `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS`. |
| `canceled` | The agent disconnected before Otherlode answered, or the collector ran out of time to shut down. |
| `shutting_down` | The collector was stopping, for example in a rollout. This clears when the new one is up. |
| `request` | The collector couldn't build the request, which is a bug. Email the line to support. |

The counter has two more reasons, `rejected` and `rate_limited`, for the `4xx` answers above. It also has `marshal`, for a payload that the collector couldn't encode. The agent gets a `400` for that one, and it is a bug too.

[What an outage costs you](how-it-works#what-an-outage-costs-you) says what is lost if Otherlode stays out of reach.

## Otherlode stores a payload but does not track it

```text
{"time":"2026-10-29T08:28:22.418Z","level":"WARN","msg":"backend stores the service's payloads but does not track the service, because the tenant's plan tracks no more services","notice":"service-over-cap","namespace":"","service":"checkout"}
```

Otherlode keeps what the service sends, but makes no findings for it. No collector setting changes that. `notice` says why:

| `notice` | `msg` | Cause |
|---|---|---|
| `service-over-cap` | `backend stores the service's payloads but does not track the service, because the tenant's plan tracks no more services` | Your plan [tracks a fixed number of services](/docs/server/scope#your-plan-tracks-a-fixed-number-of-services), and this one is over it. |
| `environment-not-tracked` | `backend stores the environment's payloads but does not track the environment, because the service already watches as many environments as its cap allows` | The service already has [as many tracked environments as it can](/docs/server/scope#a-service-watches-at-most-10-environments), and this payload's isn't one of them. |
| Any other | `backend sent a notice this collector does not know` | Otherlode is newer than the collector. Run the latest collector to see what it means. |

The linked pages say how to get the service or environment tracked. A common cause of both is a name that changes at every start, such as one built from a pod name.

The collector logs each notice at most once an hour for each service, so the line comes back while the state lasts. `otherlode_collector_forward_notices_total` counts every one. The payload was stored, so `otherlode_collector_forward_failed_total` doesn't change.

## The collector warns that it dropped fields it does not know

```text
{"time":"...","level":"WARN","msg":"dropped fields this collector does not know; its bindings are older than the agent's, so the server withholds findings from this run; upgrade to the latest collector","namespace":"...","service":"...","instance":"...","run":"...","agent_version":"...","payload":"..."}
```

The agent is newer than the collector, and redaction is on. The collector [drops what it doesn't know](redaction#fields-the-collector-does-not-know), since it can't tell whether that holds a string literal, and Otherlode then makes no claim from the run.

Run the latest collector, and then restart the services, because the mark stays on a run. The line appears once for each run, and `otherlode_collector_fields_stripped_total` counts the payloads.

## Branch history starts over or splits in two

With redaction on, the keys that identify your branches depend on the redaction secret.

- **Every branch looks new.** Someone turned redaction on or off, or changed the secret. That [starts new history](redaction#changing-the-secret-starts-new-history), and nothing carries the old one over.
- **One branch has two histories.** Two of your collectors have different secrets, or one has redaction off. Compare the `secret_fingerprint` that each logs at startup, and give [every collector the same secret](redaction#use-one-secret-for-every-collector-of-a-tenant), including the one that your test runs report through.

## A token rotation has not taken effect

The collector reads a token file again every 30 seconds. Look in its log for one of these lines. `file` is `auth` for the agent tokens and `forward` for the forward key.

```text
{"time":"2026-10-10T09:30:02.1Z","level":"INFO","msg":"token file changed","file":"auth","tokens":2}
{"time":"2026-10-10T09:30:32.1Z","level":"WARN","msg":"token file re-read failed; keeping the last good value","file":"auth","error":"/run/secrets/agent-tokens: no token found"}
```

- **`token file changed`**: the collector uses the new content from the next request on.
- **`token file re-read failed`**: the collector still uses the old tokens, and repeats the line every 30 seconds. `error` has the same text as [at startup](#a-token-key-or-secret-file-is-not-usable). Once the file is good again, the collector logs `token file re-read recovered`.
- **Neither, after a minute**: the collector doesn't see a change. Either you set the token in a variable, which needs a restart, or [the mount doesn't pass the change on](tokens#change-a-mounted-secret), as with a Kubernetes `subPath` or a single mounted file that was renamed over.

## All agents share one rate limit behind a proxy

Agents that send little get a `429` together. Behind a proxy or load balancer, every request comes from the proxy's address, so they all count against one limit. Set `OTHERLODE_COLLECTOR_CLIENT_IP_HEADER` to the header that your proxy writes, but read [Behind a proxy](limits#behind-a-proxy) first, because it isn't safe on a collector that clients can also reach directly.

## The healthcheck fails

The image checks itself with [`otherlode-collector healthcheck`](monitoring#check-health). `docker inspect` shows its output:

| Output | Cause and fix |
|---|---|
| `healthz: Get "http://127.0.0.1:4319/healthz": dial tcp 127.0.0.1:4319: connect: connection refused` | The collector is still starting, or it stopped. Read its log. If it runs on another address, set the same `OTHERLODE_COLLECTOR_ADDR` for the check. |
| `healthz: 503 Service Unavailable` | Another program answered on that port. The collector only ever answers `200` here. |
| `healthz url: address collector: missing port in address` | `OTHERLODE_COLLECTOR_ADDR` has no port. |
| `usage: otherlode-collector [healthcheck]` | The command has a misspelled or extra argument. |

## Other pages

If the collector's log shows nothing wrong, the cause may be at one of the other ends. See [troubleshooting the agent](/docs/agent/troubleshooting) and [troubleshooting Otherlode](/docs/server/troubleshooting).
