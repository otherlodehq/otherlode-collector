---
title: Blank out string literals
description: Turn on redaction in the collector so that the string literals in your conditions never leave your network, choose which ones to blank, set the secret it needs, and see what redaction doesn't hide.
order: 60
---

The agent describes each condition in your code, and that description can hold text from your source. For `if (System.getenv("ENABLE_LEGACY_DISCOUNT") != null)` it sends `ENABLE_LEGACY_DISCOUNT`. A password or key that your code compares input against is sent the same way.

With redaction on, the collector replaces that text with `…` before the payload leaves your network. It also replaces the keys that identify branches, because someone could use them to work out the text.

Redaction covers strings only. Numbers and characters in a condition, such as the `4242` in `pin == 4242`, are still sent. [What redaction does not hide](#what-redaction-does-not-hide) has the full list.

Redaction is off by default, and only the collector can do it. An agent that sends straight to Otherlode sends every literal and key as it is.

## Turn redaction on

You need to set two things: which literals to blank, and a secret. This blanks every literal:

```bash
OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS=true
OTHERLODE_COLLECTOR_REDACT_SECRET_FILE=/run/secrets/otherlode-redact-secret
```

Turn it on before your agents first report, if you can. Turning it on later has two costs:

- Otherlode treats every branch as new. See [Changing the secret starts new history](#changing-the-secret-starts-new-history).
- What Otherlode already stores stays as it arrived. See [Data already stored stays as it is](/docs/server/require-redaction#data-already-stored-stays-as-it-is).

### Choose what to blank

| Variable | Default | Effect |
|---|---|---|
| `OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS` | unset (off) | `true` blanks every string literal. `1`, `t`, `T`, `TRUE` and `True` mean the same. `false`, `0`, `f`, `F`, `FALSE` and `False` mean off. |
| `OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES` | unset | One regular expression per line. Blanks each literal that any of them matches. |

Either one turns redaction on. The collector reads them at startup. Blank every literal unless you need to read some of them in Otherlode, since a pattern hides only what you thought of.

Patterns use [Go regular expression syntax](https://pkg.go.dev/regexp/syntax). The collector tests each literal separately, without its quotes. A pattern can match any part of the literal unless you anchor it with `^` or `$`.

```bash
OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES='^sk_live_
(?i)password
^[0-9]{4}$'
```

These blank a literal that starts with `sk_live_`, one that contains `password` in any case, and one that is exactly four digits. Every other literal is sent as it is. Spaces at the start or end of a line are part of the pattern, and blank lines are skipped.

### Set the secret

Set one of these two variables. The collector doesn't start with both, or with redaction on and neither.

| Variable | Holds |
|---|---|
| `OTHERLODE_COLLECTOR_REDACT_SECRET` | The secret. The collector trims spaces around it. |
| `OTHERLODE_COLLECTOR_REDACT_SECRET_FILE` | The path of a file that holds the secret on one line, in the format of a [token file](tokens#keep-a-token-out-of-the-environment). |

Make a secret with `openssl`:

```bash
openssl rand -hex 32
```

The secret must be at least 32 bytes long and hold no control character. It must also differ from every agent token and from the forward key, because your agents hold the one and Otherlode holds the other. The collector checks that at startup, and each time it reads a token file again.

The collector reads the secret only at startup, so a changed secret file has no effect until you restart it. It doesn't start with a secret set and redaction off.

### Use one secret for every collector of a tenant

Give the same secret to every collector that sends to your Otherlode tenant, in every environment. Two collectors with different secrets give one branch two different keys, and Otherlode then keeps two histories for it.

Include the collector that your [test runs](/docs/agent/test-runs) report through, and use the same blanking settings there. A test JVM that sends without redaction sends the original keys of every production class it loads. Someone who reads your data in Otherlode can use those to guess the literals in the same classes.

To check that two collectors share a secret, compare the `secret_fingerprint` each one logs at startup. It is 16 hex characters that depend on the secret and don't reveal it.

### Check that it works

The collector logs this line at startup when redaction is on:

```text
{"time":"...","level":"INFO","msg":"redacting string literals and re-keying branch and site keys in ingested payloads","blocked_values":3,"all_literals":false,"secret_fingerprint":"765616210e4aabd4"}
```

`blocked_values` is the number of patterns. After an agent has reported, look at `/metrics`:

- `otherlode_collector_redacted_literals_total` counts the literals blanked.
- `otherlode_collector_redacted_case_keys_total` counts the [case keys](#case-keys-that-are-a-hash-code) removed.

Both are there at 0 from the start when redaction is on, and missing when it is off. The `payload` label is `manifest` or `static_baseline`, the two payloads that hold conditions.

With redaction off, the collector logs this line instead:

```text
{"time":"...","level":"INFO","msg":"redaction is off; string literals and branch keys pass through as the agent sent them"}
```

Look for one of the two lines after each change to the collector's settings. A redaction setting that the collector can't use stops it at startup, and so does a variable that starts with `OTHERLODE_`, has `REDACT` in its name and isn't a setting. A name that starts with anything else, such as `REDACT_ALL_LITERALS`, isn't checked, and leaves redaction off.

The error for a bad pattern gives its line number, counting blank lines, and quotes the part it can't read:

```text
OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES line 3: error parsing regexp: missing closing ): `(oops`
```

[Troubleshooting](troubleshooting#the-redaction-secret-is-missing-or-unusable) lists the errors about the secret. None of them quotes it.

## What redaction hides

| Part of a payload | What the collector sends with redaction on |
|---|---|
| A string literal in a condition | `…`, if your settings select it |
| A string literal in the label of a `switch` or `when` case | `…`, if your settings select it |
| Every `branch_key` and `site_key` | [A replacement made with your secret](#replace-branch-and-site-keys) |
| A case key that is the hash code of a string | [Nothing, with one gap](#case-keys-that-are-a-hash-code) |
| A field the collector doesn't know | [Nothing](#fields-the-collector-does-not-know) |

If a newer agent sends a kind of condition text that the collector doesn't recognise, the collector treats it as a string literal.

## What redaction does not hide

Everything else is sent as it arrived, including:

- **Numbers and characters in conditions.** In `pin == 4242 && grade == 'x'`, both constants are sent, even when you blank every literal. The case keys of a `switch` on a number are sent too. To keep them in your network, leave the class out in the agent. The agent's [Check these before you allow it](/docs/agent/data-sent#check-these-before-you-allow-it) shows how.
- **The rest of the condition**, such as `System.getenv(…) != null`.
- **Names** of classes, methods, parameters, source files and dependencies, with the paths of your jars.
- **Route templates**, such as `/orders/{id}`, including those written as a regular expression.
- **The service's name, namespace, version, instance ID and environment**, and the agent's include and exclude rules.
- **Your application's SBOM**, with each component's group, name, version and scope, and where the agent found the SBOM.
- **Reasons**, such as why the agent skipped a class. These are free text from the JVM or the agent.

[What the agent sends](/docs/agent/data-sent) lists every field.

## Replace branch and site keys

The agent identifies each branch outcome with a `branch_key` and each condition with a `site_key`. A key is a digest of the code that computes the condition, [including its string literals](/docs/agent/data-sent#branch-and-site-keys). The payload holds everything else that goes into the digest. So someone with a blanked payload and its original key could guess the literal, compute the key and compare. A short literal, such as a flag name or a host name, takes few guesses.

With redaction on, the collector replaces every key with the HMAC-SHA256 of that key under your secret, cut to 32 lowercase hex characters. The same key always gets the same replacement, so Otherlode can still follow a branch from one build to the next. Someone who reads your data in Otherlode can't test a guess without the secret or an agent token.

### Who can still test a guess

Someone who can read your data in Otherlode and also has an agent token can test a guess. They send the collector a key built from a guessed literal, the collector replaces it as it does any other, and they look for the result among the real keys. Any agent token the collector accepts will do, whichever service it was meant for. Give agent tokens only to the services that run the agent.

### Changing the secret starts new history

A new secret changes every key, and so does turning redaction on or off. Otherlode then sees every branch and site as new. The history under the old keys stops growing, and nothing carries it over. Pick the secret once, and keep it.

### Case keys that are a hash code

Java compiles a `switch` on a string into a `switch` on the string's hash code. When the agent can't turn that back into the original, it sends the hash codes as case keys, and a hash code also lets someone test a guess. With redaction on, the collector removes:

- Every case key of a `switch` that the agent marks as one on hash codes (`string_hash_code_switch`), even if your patterns would let the string through.
- Any case key that equals the hash code of a literal blanked in the same method, for agents that don't send the mark. This can also remove the key of an ordinary integer case that happens to have the same value.

Otherlode shows such a case without a name, and can't match it from one build to the next.

One gap remains. An agent that doesn't send the mark can send a hash code whose literal isn't in the payload, because the agent couldn't describe the condition that holds it. The collector can't recognise that hash code, so it sends it.

## Fields the collector does not know

An agent that is newer than the collector can send fields that the collector doesn't know, and the collector can't tell whether such a field holds a literal. With redaction on, it drops every unknown field from every payload and sets `fields_stripped` on each payload that lost one. It logs a warning once for each run:

```text
{"time":"...","level":"WARN","msg":"dropped fields this collector does not know; its bindings are older than the agent's, so the server withholds findings from this run; upgrade to the latest collector","namespace":"...","service":"...","instance":"...","run":"...","agent_version":"...","payload":"..."}
```

Otherlode stores and shows that run, but [makes no claim from it](/docs/server/how-it-works#a-run-with-dropped-or-unknown-fields-makes-no-claim), since a dropped field could be one it judges by. To fix it, upgrade to the latest collector and then restart the services, because the mark stays on a run.

`otherlode_collector_fields_stripped_total` counts the marked payloads. With redaction off, the collector forwards unknown fields and marks nothing.

## Let Otherlode refuse payloads that were not blanked

An agent can reach Otherlode without passing through your collector, for example in a test JVM that was set up in a hurry. To catch that, an admin can turn on [Require redacted payloads](/docs/server/require-redaction) in Otherlode.

With redaction on, the collector sends its secret's fingerprint in an `Otherlode-Redaction` header with every payload. Once you require it, Otherlode refuses a payload with no fingerprint, or with another secret's. It doesn't store a refused payload, but by then the payload has already left your network, with any literals that were not blanked. To stop such a payload from leaving, [block Otherlode's ingest host](/docs/server/require-redaction) for everything but the collector.

The collector passes the `403` on to the agent and logs the reason as `backend_error`:

```text
{"time":"...","level":"WARN","msg":"sink refused delta batch","error":"sink answered Forbidden: backend returned 403 Forbidden for service \"demo\" instance \"i1\"","status":403,"unlogged_sink_refusals":0,"backend_error":"redaction_secret_mismatch"}
```

| `backend_error` | Cause |
|---|---|
| `redaction_required` | This collector has redaction off. |
| `redaction_secret_mismatch` | Its secret isn't the one Otherlode expects. |

Fix the setting and restart the collector. A running agent keeps its counts and sends them again at its next flush.

The header catches mistakes. It doesn't prove which collector sent a payload, since anyone who sees a forwarded request or the startup log can copy the fingerprint.
