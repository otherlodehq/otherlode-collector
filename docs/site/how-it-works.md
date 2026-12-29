---
title: How the collector works
description: What the collector does with each payload, what its 202 tells an agent, what an outage of Otherlode costs you, and which collector and agent versions work together.
order: 100
---

The collector is a small HTTP service that you can run between your agents and Otherlode. [Add a collector](add) helps you decide whether you need one. This page explains how it treats your data, and what happens when something goes wrong.

## What happens to a payload

For each payload an agent sends, the collector:

1. Checks the request, including its size, its agent token, and that it names a service, an instance and a run.
2. Makes the changes you turned on: the [environment and namespace](environment-and-namespace) stamps, and [redaction](redaction).
3. Forwards the result to Otherlode and waits for the answer.
4. Answers the agent and drops the payload.

The collector never writes a payload to disk, and it holds one in memory only while the agent's request is open. It doesn't combine payloads or add up counts, so each one leaves on its own. If you haven't set a forward URL, it logs each payload's identity and sizes, and sends nothing.

[What the collector sends](data-sent) lists exactly what leaves your network.

## A 202 means Otherlode has stored the payload

With a forward URL set, the collector tries once to forward each payload, and it answers the agent `202` only when Otherlode answered `202`. The agent gets an error for anything else, and keeps its counts. [Forwarding](forwarding#what-the-agent-gets-back) lists each answer.

An agent sends running totals, and leaves out any total that was confirmed and hasn't changed since. It builds a payload that failed again at its next flush, from the live totals, so a refused payload arrives one flush interval later. [What the agent sends](/docs/agent/data-sent#when-the-receiver-is-down-or-refuses-a-payload) has the details.

## What an outage costs you

While Otherlode is down, your agents hold their counts in memory and send them again at each flush. The collector has no queue to fill up. An agent that keeps running loses nothing, and catches up from its own totals when Otherlode answers again. Until then, what you see in Otherlode leaves out the hits it hasn't received.

A process that stops during the outage takes its undelivered counts with it, so Otherlode never hears about the code that ran only in that time. That code, or an endpoint called only then, can read as never hit or never called, with nothing to say that counts are missing. A deploy during an outage does this to every instance it replaces, so hold deploys until the outage is over if you can. The agent's page covers [what a crash loses](/docs/agent/data-sent#what-a-crash-loses), and how the agent [tells Otherlode that counts are missing](/docs/agent/data-sent#pending-counts) when it can.

A slow Otherlode makes each agent's send slower, up to the [time limits](forwarding#time-limits). Past those the agent gets a `503`, and `otherlode_collector_forward_failed_total` goes up.

## The collector won't start on a setting it can't use

The collector checks every setting at startup. If one is invalid, or two contradict each other, it logs one error and exits with code 1. It never falls back to a default. It also refuses to start in these cases:

- No agent token is set. You can opt out with `OTHERLODE_COLLECTOR_INSECURE_NO_AUTH`, which leaves the endpoint open. See [tokens](tokens).
- Redaction is on with no secret, or a secret is set with redaction off. See [redaction](redaction#set-the-secret).
- A forward key is set with no forward URL.
- A variable that starts with `OTHERLODE_` and has `REDACT` in its name isn't a setting.

So a bad value, or a wrong name such as `OTHERLODE_COLLECTOR_REDACT_LITERALS`, can't leave redaction off unnoticed. Any other variable that starts with `OTHERLODE_COLLECTOR_` and isn't a setting gets a [warning at startup](troubleshooting#warnings-at-startup). [Configuration](configuration) lists what each setting accepts.

The two token files are the only settings the collector reads again while it runs. If a file is broken then, the collector [keeps the last good tokens](tokens#when-a-file-cannot-be-read).

## Run the latest collector

The collector has its own version numbers, separate from the agent's. Run the latest release, and upgrade the collector before the agents that send to it.

| Collector and agent | What happens |
|---|---|
| The collector is newer | Everything works. |
| The collector is older, and redaction is off | Everything works. The collector forwards fields it doesn't know as they arrived. |
| The collector is older, and redaction is on | The collector [drops the fields it doesn't know](redaction#fields-the-collector-does-not-know) and marks the run. Otherlode stores the run but [makes no claim from it](/docs/server/how-it-works#a-run-with-dropped-or-unknown-fields-makes-no-claim). |

Runs that start after you upgrade the collector count again.

## The collector has no TLS

Agents reach the collector over plain HTTP. If they cross a network you don't control, [put a TLS proxy in front](deploy#put-a-tls-proxy-in-front). The collector itself can forward over `https`.
