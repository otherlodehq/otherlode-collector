---
title: Rate and memory limits
description: How many requests a client address can send and how to set that behind a proxy, how large a payload can be, how many the collector handles at once, and how to work out the memory it needs.
order: 70
---

The collector limits how fast one client can send, how large a payload can be, and how many payloads it handles at once. The defaults suit most fleets, with one exception: if your agents reach the collector through a proxy, tell it [which header holds the client's address](#behind-a-proxy).

An agent that meets a limit keeps its counts and sends them again at its next flush, so while its process runs, a refused request only delays data.

## Rate limit

Each client address can send 5 requests per second, with a burst of 20. The limit covers every path under `/v1/otherlode/`, and never `/healthz` or `/metrics`.

| Variable | Default | Meaning |
|---|---|---|
| `OTHERLODE_COLLECTOR_RATE_LIMIT_RPS` | `5` | Requests per second for each address. `0` turns the limit off. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_BURST` | `20` | How many requests one address can send at once |

A request over the limit gets a `429` with the body `rate limit exceeded`. `Retry-After` gives the whole seconds until the next request can pass, which is always `1` at the default rate. `otherlode_collector_rate_limited_total` counts these.

The collector applies the limit before it checks the token. So it also slows down a sender with no valid token, and a request with a wrong token uses up the address's allowance.

With the limit off, the collector logs this at startup:

```text
{"time":"...","level":"WARN","msg":"rate limiting disabled; ingest endpoints accept requests unthrottled"}
```

### Many instances behind one address

An agent sends every 60 seconds by default, so many instances can share one address without coming near 5 requests per second. The exception is startup, when each instance sends its manifest, its class listing and its static baseline at about the same time, and the last two can take several requests each. If several instances behind one NAT address start together, they can use up the burst. If you see `429`s then, raise `OTHERLODE_COLLECTOR_RATE_LIMIT_BURST`.

The agent [sends what was refused again later](/docs/agent/data-sent#when-the-receiver-is-down-or-refuses-a-payload), so a `429` only delays it.

### Behind a proxy

Behind a reverse proxy or load balancer, every request comes from the proxy's address, so all your agents share one limit. Name the header that your proxy writes the client's address into:

```bash
OTHERLODE_COLLECTOR_CLIENT_IP_HEADER=X-Forwarded-For
```

If the header holds a list, the collector uses the last entry, which is the one that the nearest proxy added. It does the same when the header appears on several lines. If a request has no such header, the collector uses the address of the connection.

**Set this only when nothing can reach the collector except through that proxy**, and the proxy overwrites the header or appends to it. The collector trusts what the header says, so a client that connects directly could give itself a new allowance with every request.

### IPv6

Each IPv6 address has a limit of its own. One sender can hold a whole `/64` of them, so if the collector faces the internet, give each `/64` one limit:

```bash
OTHERLODE_COLLECTOR_RATE_LIMIT_IPV6_PREFIX=64
```

Leave it at the default of `128` when many agents share a `/64`, as they often do in VPC subnets and per-node pod ranges.

### Tracked addresses

The collector keeps track of up to 100,000 addresses. When a new one arrives after that, it forgets the address it has gone longest without hearing from. A forgotten address starts again with a full burst, so a flood of new addresses never locks anyone out. An address that sends nothing for 10 minutes can be forgotten too.

## Payload size

These limits are fixed. The agent [splits its payloads](/docs/agent/data-sent#chunk-caps) to stay below them.

| Limit | Value | Over it |
|---|---|---|
| Request body | 16 MiB | `413` with `request body too large` |
| Elements in the payload | [Depends on the payload](#element-limit) | `413` with `payload has too many elements` |
| Time for the whole request to arrive | 10 seconds | The collector closes the connection without an answer. A body that arrives after 9 seconds gets a `503`. |

### Element limit

A small body can hold a payload that takes a lot of memory to decode, so the collector also counts what is in it. An element is one message or one entry of a repeated field, at any depth. A call edge inside a branch site inside a probe counts as three.

| Payload | Most elements |
|---|---|
| Delta batch | 500,000 |
| Manifest | 100,000 |
| Static baseline chunk | 200,000 |
| Class listing chunk | 100,000 |

[Troubleshooting](troubleshooting#413) says what the collector logs for one over the limit, and what to do.

## Decode cap

`OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES` caps how many payloads the collector decodes at one time. The default is the number of CPUs that Go uses. A higher number takes more memory and doesn't decode any faster. You can't turn the cap off.

A payload that finds no free decode slot waits up to 1 second. Then the agent gets a `503` with `Retry-After: 1`, `otherlode_collector_ingest_rejected_total{reason="busy"}` goes up, and the collector logs a warning, at most once a minute:

```text
{"time":"...","level":"WARN","msg":"refusing delta batch: no decode slot came free","wait":"1s","max_concurrent_decodes":4,"unlogged_busy_refusals":17}
```

`unlogged_busy_refusals` counts the refusals since the line before that got no line of their own.

Look at Otherlode before you raise the cap. A payload holds its decode slot until it [starts on its way to Otherlode](forwarding#the-forward-limit), so when Otherlode is slow, the forwards fill up first and the decode slots after them. A slow upload doesn't hold a slot, because the collector reads the whole body first.

## Worst-case memory

At its busiest, the collector holds three things:

| What | At most |
|---|---|
| Payloads being decoded | `OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES` × about 230 MiB. That is the most that one payload within the element limits took in Otherlode's own ingest, which uses the same decoder |
| Payloads on their way to Otherlode | `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS` × the size of a payload, which is about that of the body the agent sent |
| Bodies waiting for a decode slot | 16 MiB for each request, for at most 1 second. There is no cap on how many can wait. |

An agent keeps each payload under 8 MiB, so the last two stay lower when only agents can reach the collector. The collector keeps no queue, so its memory doesn't grow with the length of an outage.

To bound the memory:

1. Set a memory limit on the container, and set `GOMEMLIMIT` a little below it.
2. Keep the agent token on. Without it, anyone who can reach the collector can send it large bodies.
3. Keep the rate limit on, unless a proxy in front already limits requests.

To size a collector, start from the defaults and watch two counters: `otherlode_collector_ingest_rejected_total` with the reason `busy`, and `otherlode_collector_rate_limited_total`. See [Health checks, metrics and logs](monitoring).

## Connection timeouts

These are fixed:

| Timeout | Value |
|---|---|
| Request headers | 5 seconds |
| Whole request, body included | 10 seconds |
| Response, counted from the end of the request headers | 10 seconds |
| Idle connection | 60 seconds |

Within these, the collector gives itself 9 seconds to deal with a request. [Time limits](forwarding#time-limits) says how that is spent.
