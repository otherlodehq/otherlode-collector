---
title: Add a collector
description: When to put a collector between your agents and Otherlode, what it adds and what it doesn't, and how to move an agent onto or off a collector.
order: 5
---

An agent can send straight to Otherlode at `https://ingest.otherlode.dev` with an ingest key, as the [quickstart](/docs/start/quickstart) does. A collector is an optional service you run in your network, between your agents and Otherlode. Add one when you need any of the things below.

## What a collector adds

- **Redaction.** The collector can blank the string literals in branch conditions and in string `switch` and `when` case labels before a payload leaves your network. It also replaces branch and site keys, which could otherwise give a literal away. An agent that sends straight to Otherlode sends literals as your code holds them. See [Blank out string literals](redaction). If your tenant [requires redacted payloads](/docs/server/require-redaction), Otherlode refuses every payload that didn't come through a collector with redaction on.
- **One place that holds the ingest key.** Your JVMs hold a token for the collector, and never your ingest key. See [Set and rotate tokens](tokens).
- **One host that sends to the internet.** Your applications send only to the collector, inside your network. A JVM with no route to the internet still reports.
- **One place to name the environment.** The collector can fill in the environment and the service namespace on every payload it forwards. See [Set the environment and namespace](environment-and-namespace).

A collector doesn't make delivery safer. It keeps no queue, and holds a payload only while the agent waits for Otherlode's answer. The agent sends again what Otherlode didn't store, with or without a collector. See [What an outage costs you](how-it-works#what-an-outage-costs-you).

## Move an agent onto a collector

1. Deploy the collector with an ingest key as its forward key. See [Deploy the collector](deploy).
2. Set each agent's `exportUrl` to the collector's URL, and `OTHERLODE_AUTH_TOKEN` to the collector's agent token in place of the ingest key. Restart the JVM.
3. Check that the service still reports. See [Confirm the service appears](/docs/server/connect#confirm-the-service-appears).
4. If each deployment had an ingest key of its own, revoke the keys the agents held and keep the collector's. See [Revoke a key](/docs/server/api-keys#revoke-a-key).

The run that starts after the restart sends through the collector. Earlier runs keep their data. If the collector has redaction on, Otherlode treats every branch as new, because [the keys that name branches change](redaction#changing-the-secret-starts-new-history).

## Move an agent off a collector

Set the agent's `exportUrl` to `https://ingest.otherlode.dev` and `OTHERLODE_AUTH_TOKEN` to an ingest key, then restart the JVM. While your tenant requires redacted payloads, Otherlode refuses what the agent sends this way.
