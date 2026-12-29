---
title: Configuration
description: Every collector setting with its default and the values it accepts, the combinations that stop startup, the command line, and the proxy and Go variables that change what the collector does.
order: 20
---

You configure the collector with environment variables. There are 23, and all of them start with `OTHERLODE_COLLECTOR_`. Only an agent token is required, and [Deploy the collector](deploy) shows a first run.

The collector reads its settings once, at startup, so restart it after a change. The two token files are the exception. It reads those again every 30 seconds.

## Rules for every setting

- **A bad value stops startup.** The collector logs one `ERROR` line that names the variable, and exits with code 1. It never falls back to the default. [Troubleshooting](troubleshooting#the-collector-does-not-start) lists the lines.
- **A name it doesn't know has no effect, and logs a warning.** That is any variable that starts with `OTHERLODE_COLLECTOR_` and isn't on this page. If its name has `REDACT` in it, the collector [doesn't start](troubleshooting#the-environment-namespace-or-redaction-settings-are-wrong). It passes over the variables that Kubernetes adds for a Service.
- **It checks settings that have no effect too.** A forward timeout still has to parse when there is no forward URL, for example.
- **An empty value counts as unset**, and gives the default.
- **Spaces count**, except where a table below says that the collector trims them.
- **A boolean** is `1`, `t`, `T`, `TRUE`, `true`, `True`, `0`, `f`, `F`, `FALSE`, `false` or `False`. `yes`, `no`, `on` and `off` don't work.
- **A duration** needs a unit, as in `500ms`, `5s` or `1m30s`.
- **A variable ending in `_FILE`** holds a path inside the container. [Set and rotate tokens](tokens#keep-a-token-out-of-the-environment) describes the file.

## Listening and logs

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_ADDR` | `:4319` | The `host:port` to listen on. With no host, it listens on every address. It serves plain HTTP, so [put a TLS proxy in front](deploy#put-a-tls-proxy-in-front) if agents cross a network you don't control. |
| `OTHERLODE_COLLECTOR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`, in any letter case. `warning` doesn't work. You can add an offset, such as `warn+1` or `info-2`, for a threshold between two levels, which are 4 apart. |

[Health checks, metrics and logs](monitoring#read-the-logs) describes the log lines.

## Agent token

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_AUTH_TOKEN` | None | One token, or several separated by commas. The collector trims spaces around each. |
| `OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE` | None | The path of a file with one token per line. |
| `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH` | `false` | A boolean. `true` lets the collector start with no token and accept payloads from anyone who can reach it. It has no effect when you set a token or a token file. |

An agent sends its token as [`authToken`](/docs/agent/configuration#authtoken). See [Set and rotate tokens](tokens).

## Forwarding

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_URL` | None, so the collector [only logs payloads](deploy#try-it-without-forwarding) | An `http` or `https` URL with a host. It can have a path, but no user name, password, query or fragment. The collector removes trailing slashes. For Otherlode, use `https://ingest.otherlode.dev`. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN` | None, so it sends no `Authorization` header | The key to send to the forward URL, with no control character in it. The collector trims spaces around it. For Otherlode, use an [ingest key](/docs/server/connect#create-an-ingest-key). |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE` | None | The path of a file that holds exactly one key. |
| `OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT` | `8s` | How long to wait for Otherlode's answer. A duration above zero and below `9s`. |
| `OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS` | `32` | How many payloads can be on their way to Otherlode at one time. A whole number above 0. |

See [Forwarding](forwarding) for how the timeout and the limit affect your agents.

## Environment and namespace

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_ENVIRONMENT` | None, so the agent's value passes through | UTF-8 text of up to 1024 bytes |
| `OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION` | `insert` | `insert` or `upsert`, in any letter case |
| `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE` | None, so the agent's value passes through | UTF-8 text of up to 1024 bytes, except `.` and `..` |
| `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE_ACTION` | `insert` | `insert` or `upsert`, in any letter case |

`insert` fills in a missing value and keeps the agent's own. `upsert` always writes the collector's. The collector trims spaces around all four, and a value of only spaces counts as unset. Read [Set the environment and namespace](environment-and-namespace) before you change either on a running service.

## Redaction

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS` | `false` | A boolean. `true` blanks every string literal. |
| `OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES` | None | One regular expression per line, in [Go's syntax](https://pkg.go.dev/regexp/syntax). The collector blanks a literal that any of them matches. Case matters, unless a pattern starts with `(?i)`. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET` | None | A secret of at least 32 bytes, with no control character in it. The collector trims spaces around it. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET_FILE` | None | The path of a file that holds exactly one such secret. The collector reads it only at startup. |

Either of the first two turns redaction on, and redaction needs a secret. Decide on redaction and its secret before your agents first report, because changing either later makes Otherlode treat every branch as new. See [Blank out string literals](redaction).

## Limits

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_RATE_LIMIT_RPS` | `5` | Requests per second for each client address. A number of 0 or more, such as `0.5`. `0` turns the limit off. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_BURST` | `20` | How many requests one client address can send at once. A whole number above 0, or any whole number when the rate is `0`. |
| `OTHERLODE_COLLECTOR_RATE_LIMIT_IPV6_PREFIX` | `128` | A whole number from 1 to 128. IPv6 addresses that share this many leading bits share one limit. |
| `OTHERLODE_COLLECTOR_CLIENT_IP_HEADER` | None, so the limit uses the connection's address | The name of the request header that holds the client's address, such as `X-Forwarded-For`. Set it only when every request comes [through a proxy that writes it](limits#behind-a-proxy). |
| `OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES` | The number of CPUs, as Go's `GOMAXPROCS` counts them | How many payloads the collector decodes at one time. A whole number above 0. |

The collector doesn't check the header name, so a misspelled one has no effect. See [Rate and memory limits](limits).

## Combinations that stop startup

The collector also refuses to start when:

- it has no agent token, and `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH` isn't true;
- a token, key or secret is set both as a value and as a file;
- a forward key is set with no forward URL;
- an action is set, even to `insert`, with no environment or namespace to go with it;
- a variable that starts with `OTHERLODE_` and has `REDACT` in its name isn't one of the settings above;
- redaction is on with no secret, or a secret is set with redaction off; or
- the redaction secret is the same as an agent token or the forward key.

## Command line

The collector takes no flags.

| Command | What it does |
|---|---|
| `otherlode-collector` | Starts the collector. It exits with 1 if startup fails or the server stops with an error, and with 0 after a clean shutdown. |
| `otherlode-collector healthcheck` | [Checks a running collector](monitoring#check-health) and exits. It reads only `OTHERLODE_COLLECTOR_ADDR`. |

With any other argument, it prints `usage: otherlode-collector [healthcheck]` and exits with 2.

## Proxy and Go variables

| Variable | Effect |
|---|---|
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` | The [proxy that forwards go through](forwarding#proxies). |
| `SSL_CERT_FILE` | A PEM file of the certificate authorities to trust. See [Proxies](forwarding#proxies). |
| `GOMAXPROCS` | How many CPUs Go uses, and the default for `OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES`. |
| `GOMEMLIMIT` | Go's soft memory limit. See [Bound the memory](limits#worst-case-memory). |
