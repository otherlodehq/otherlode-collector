---
title: Set and rotate tokens
description: Set the agent token and the forward key from a variable or a file, and replace either one without refusing an agent or losing a payload.
order: 30
---

The collector uses two secrets:

- The **agent token** is what your agents send to the collector.
- The **forward key** is what the collector sends to Otherlode. It is an Otherlode ingest key.

They are separate, and the collector never sends one in place of the other. If you turn on redaction, the collector needs a third secret, which [never leaves it](redaction#set-the-secret).

## Set the agent token

Choose any long random value, such as the output of `openssl rand -hex 32`. Give it to the collector in one of these variables:

| Variable | Holds |
|---|---|
| `OTHERLODE_COLLECTOR_AUTH_TOKEN` | One token, or several separated by commas, so a token can't contain a comma. The collector trims spaces around each. |
| `OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE` | The path of a file with one token per line. |

Set the same token on each agent as [`authToken`](/docs/agent/configuration#authtoken). It has to match exactly, including upper and lower case.

The collector doesn't start with both variables set, or with an empty entry in the list, such as `a,,b` or a trailing comma. It doesn't start with neither set either, unless you set `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH=1`. That accepts payloads from anyone who can reach the collector, so use it only on a machine nothing else can reach.

An agent whose token the collector doesn't accept gets a `401`. The collector [logs a warning](troubleshooting#401), and `otherlode_collector_auth_rejected_total` goes up. `/healthz` and `/metrics` need no token.

## Keep a token out of the environment

Anyone who can inspect the container or its process can read an environment variable. A file avoids that, and you can change it without a restart:

```bash
OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE=/run/secrets/collector-tokens
```

```text
# agents on the old token until the fleet has rolled
old-token
new-token
```

Put one token on each line. The collector trims spaces around it, and skips blank lines and lines that start with `#`, so a token in a file can't start with `#`. The path must lead to a regular file of at most 1 MiB. A symbolic link to one works.

The collector's image runs as the user ID 65532, and that user has to be able to read the file. For a file on a Docker host, give it to that user and nobody else, then mount it:

```bash
sudo chown 65532 collector-tokens
sudo chmod 400 collector-tokens
```

Without that, the collector stops at startup with `permission denied`. In Kubernetes, a Secret [mounted as a volume](#change-a-mounted-secret) can be read by that user unless you set a stricter `defaultMode`.

The collector reads the file again every 30 seconds. When its tokens have changed, it logs how many there are:

```text
{"time":"...","level":"INFO","msg":"token file changed","file":"auth","tokens":2}
```

To change the file, write a new one and rename it over the old one. The collector could otherwise read it half written, and refuse agents until it reads it again.

### When a file cannot be read

At startup, a file that is missing or holds no token stops the collector, even with `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH` set.

After that, the collector keeps the last good tokens, so a broken file can't lock every agent out. It logs a warning at each failed read:

```text
{"time":"...","level":"WARN","msg":"token file re-read failed; keeping the last good value","file":"auth","error":"open /run/secrets/collector-tokens: no such file or directory"}
```

Each failure also adds one to `otherlode_collector_token_reload_failures_total{file="auth"}`. Alert on it, because nothing else tells you that your new tokens didn't load. The collector logs `token file re-read recovered` once the file is good again.

A file that holds the redaction secret counts as broken too.

## Give each team its own token

The collector accepts every token on its list, so you can make one for each team or service. If one leaks, you replace it without touching the others:

```text
# checkout team
<the checkout team's token>
# billing team
<the billing team's token>
```

To take a team's access away, delete its line. The collector refuses that token within 30 seconds.

A token only lets an agent in. It doesn't limit which service names the agent can report, and neither the collector's log nor Otherlode says which token a payload came with.

## Rotate the agent token

The collector accepts every token on its list, so you can move agents one at a time.

1. Add the new token beside the old one. In a file, add a line and wait 30 seconds. In a variable, list both and restart the collector:

	```bash
	OTHERLODE_COLLECTOR_AUTH_TOKEN=old-token,new-token
	```

2. Set the new token on every agent, and restart them.
3. Remove the old token from the file, or from the variable and restart the collector.
4. Watch `otherlode_collector_auth_rejected_total`. If it goes up, an agent still has the old token. That agent keeps its counts while it runs, so put the old token back until you have moved it.

The collector can't tell you which agents still use the old token, so keep your own list.

## Change a mounted secret

Whether a new value reaches the collector depends on how you mount the file:

| How the file is mounted | What happens when you change the secret |
|---|---|
| Kubernetes secret, as a volume | Kubernetes updates the file, often within a minute or two. The collector reads it within the next 30 seconds. |
| Kubernetes secret, with `subPath` | Kubernetes never updates the file. Restart the pod. |
| One file mounted into a container, such as a Compose `secrets:` entry with `file:`, or `-v ./tokens:/run/secrets/tokens` | Edit the file in place. If you rename a new file over it, the container keeps reading the old one, with no warning. To use a rename, mount the directory. |
| A file in a mounted directory, or on the host | Rename a new file over it. The collector reads it within 30 seconds. |
| Docker Swarm secret | Swarm replaces the container, which reads the new file when it starts. |

Look for the `token file changed` line to check that the new value arrived.

To mount the Secret from [Run it on Kubernetes](deploy#run-it-on-kubernetes) as files, replace the `env` entries for the agent token and the ingest key with these, and add the volume:

```yaml
    spec:
      containers:
        - name: collector
          env:
            - name: OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE
              value: /etc/otherlode/agent-token
            - name: OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE
              value: /etc/otherlode/ingest-key
          volumeMounts:
            - name: secrets
              mountPath: /etc/otherlode
              readOnly: true
      volumes:
        - name: secrets
          secret:
            secretName: otherlode-collector
```

## Set the forward key

[Create an ingest key](/docs/server/connect#create-an-ingest-key) in Otherlode, and give it to the collector in one of these variables, together with `OTHERLODE_COLLECTOR_FORWARD_URL`:

| Variable | Holds |
|---|---|
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN` | The key. The collector trims spaces around it. |
| `OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE` | The path of a file that holds the key. |

```bash
OTHERLODE_COLLECTOR_FORWARD_URL=https://ingest.otherlode.dev
OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE=/run/secrets/forward-key
```

The file works like an agent token file, except that it must hold exactly one key. The collector reads it every 30 seconds, and keeps the last good key if it can't. The log lines and the counter then say `forward` where they say `auth` for an agent token file.

The collector doesn't start with both variables set, with a key and no forward URL, or with a key that is blank or holds a control character. [Troubleshooting](troubleshooting#the-forward-key-settings-are-wrong) lists the errors.

## Rotate the forward key

Your Otherlode tenant can have several live keys, so the old one keeps working until you revoke it.

1. Create a new ingest key in Otherlode, and leave the old one live. See [Replace a key without a gap](/docs/server/api-keys#replace-a-key-without-a-gap).
2. Give the collector the new key. In a file, replace the old key and wait 30 seconds. In a variable, set the new key and restart the collector.
3. Check that `otherlode_collector_forward_delivered_total` still goes up.
4. Revoke the old key in Otherlode.

Don't put both keys in the file. The collector refuses a file with two keys and goes on using the one it had:

```text
{"time":"...","level":"WARN","msg":"token file re-read failed; keeping the last good value","file":"forward","error":"/run/secrets/forward-key: found 2 tokens, want exactly one"}
```
