---
title: What the collector sends
description: Exactly what leaves the collector, what it changes or removes first, what it never sends, and what it stores and writes to its log.
order: 90
---

The collector sends one thing: the payloads your agents gave it, to the forward URL you set. It opens no other connection, and it doesn't report to Otherlode about itself. With no forward URL, it sends nothing at all.

It passes a payload on as it arrived unless you turn on [redaction](redaction) or set an [environment or namespace](environment-and-namespace). So most of the answer to "what leaves my network?" is in [What the agent sends](/docs/agent/data-sent), which lists every field. This page covers what the collector does to those fields.

## What leaves with redaction off or on

Redaction is off until you turn it on.

| In the payload | Redaction off | Redaction on |
|---|---|---|
| String literals in conditions and in case labels | Sent | Sent as `…`, if your settings select them |
| Numbers, characters and names in conditions | Sent | Sent |
| `branch_key` and `site_key` | Sent | [Replaced](redaction#replace-branch-and-site-keys) with an HMAC made with your secret |
| Case keys that are the hash code of a string | Sent | [Removed](redaction#case-keys-that-are-a-hash-code), with one gap |
| Other case keys, such as the `1` in `case 1:` | Sent | Sent, unless the number equals the hash code of a literal blanked in the same method |
| Fields the collector doesn't know | Sent | [Removed](redaction#fields-the-collector-does-not-know), and the payload is marked `fields_stripped` |
| Names of classes, methods, routes, dependencies and files | Sent | Sent |
| Counts and times | Sent | Sent |
| Service name, version, instance ID and run ID | Sent | Sent |
| Environment and namespace | Sent, or filled in or replaced with [your value](environment-and-namespace) | The same |

Redaction covers only the string literals in conditions, and the keys and hash codes that could give one away. **It doesn't cover numbers and characters**, so the `4242` in `pin == 4242` is sent even when you blank every literal. It doesn't look for sensitive text in any other field either. The agent's [Check these before you allow it](/docs/agent/data-sent#check-these-before-you-allow-it) lists the parts that can hold something sensitive, and what you can do about each.

Two of the four payloads hold conditions and keys: the [probe manifest](/docs/agent/data-sent#probe-manifest) and the [static baseline](/docs/agent/data-sent#static-baseline-chunk). The [delta batch](/docs/agent/data-sent#delta-batch) holds counts, and the [class listing](/docs/agent/data-sent#class-listing-chunk) holds class names.

## The request it sends

Each payload becomes one `POST` to your forward URL followed by the path the agent used, such as `https://ingest.otherlode.dev/v1/otherlode/deltas`. The body is the payload as protobuf. These are all the headers:

| Header | Value |
|---|---|
| `Authorization` | `Bearer <forward key>`, if you set a forward key |
| `Otherlode-Redaction` | The fingerprint of your redaction secret, 16 hex characters, while redaction is on. It doesn't reveal the secret |
| `Content-Type` | `application/x-protobuf` |
| `User-Agent` | `Go-http-client/1.1` or `Go-http-client/2.0`. It doesn't name the collector or its version |
| `Accept-Encoding` | `gzip` |
| `Host`, `Content-Length` | The host of the forward URL, and the size of the body |

Otherlode also sees the address the connection comes from, which is that of the collector or of your proxy or NAT gateway. If `HTTPS_PROXY` or `HTTP_PROXY` applies to the forward URL, the request goes through [that proxy](forwarding#proxies).

## What the collector never sends

- The agent token, or any other header from the agent's request.
- The agent's IP address, or the header you named in `OTHERLODE_COLLECTOR_CLIENT_IP_HEADER`.
- The redaction secret.
- Its host name, its version, or anything else about the machine it runs on.
- A payload that failed one of its checks. [Troubleshooting](troubleshooting) lists what the collector refuses and why.

## What the collector stores

Nothing. It writes no file and keeps no queue. It holds a payload in memory only while the agent's request is open, which is about 10 seconds at most.

The files it reads are the [token files](tokens) and the redaction secret file you name in its settings.

## What the collector logs

The collector writes its log to standard output, so your own log pipeline decides where it goes. A log line never holds a string literal from your code, a branch or site key, a token, a secret, or the body of a payload. These are the things from your side that a line can hold:

| In the log | In which lines |
|---|---|
| Namespace, service, instance ID and run ID | Warnings about one service, such as an [environment mismatch](environment-and-namespace#watch-for-mismatches) or dropped fields. Failed forwards name the service and instance |
| Environment and agent version | The same warnings, where they matter |
| The forward URL | A failed forward, and the warning about plain `http` |
| An error code from Otherlode, up to 64 bytes | A forward that Otherlode refused, as `backend_error` |
| Paths of token and secret files | An error about reading one |
| Your setting's value | An error about a setting that isn't valid. It never quotes a token, a key, a secret, or a forward URL that holds an `@` |
| The fingerprint of the redaction secret | The startup line for redaction |

`/metrics` holds counts and the names of payload types and reasons, and nothing from your code. [Health checks, metrics and logs](monitoring) lists the log lines and the counters.

### When no forward URL is set

With no `OTHERLODE_COLLECTOR_FORWARD_URL`, the collector answers `202` to each valid payload, logs one line about it, and discards it. This is the line for a delta batch:

```text
{"time":"...","level":"INFO","msg":"received delta batch","namespace":"","service":"checkout","instance":"checkout-7d9f","run":"...","environment":"staging","test_run":false,"agent_version":"...","deltas":412,"endpoint_deltas":18,"dependency_deltas":3}
```

Every line has the fields from `namespace` to `agent_version`, with any environment or namespace you set already filled in. The rest are sizes, times, yes-or-no values and whether an SBOM was found:

| `msg` | Fields |
|---|---|
| `received delta batch` | `deltas`, `endpoint_deltas`, `dependency_deltas`, and `counts_pending_since` when it is not 0 |
| `received probe manifest` | `probes`, `call_edges`, `class_locations`, `skipped_classes`, `failed_classes`, `endpoints`, `disabled_endpoint_modules`, `dependencies`, `referenced_classes`, `class_references`, `external_classes`, `references_recorded`, `dependencies_listed`, `framework_markers`, `nothing_to_probe_classes`, `counts_pending_since` when it is not 0, and `sbom` and `sbom_components` when the manifest has an SBOM report |
| `received static baseline` | `scanned_at`, `chunk`, `chunk_count`, `declared_classes`, `declared_call_edges`, `declared_referenced_classes`, `unreadable_classes`, `unprobed_classes`, `unprobed_references_recorded` |
| `received class listing` | `listed_at`, `chunk`, `chunk_count`, `class_names`, which is a number |
