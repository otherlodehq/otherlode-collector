---
title: Set the environment and namespace
description: Give every payload that passes through the collector an environment or a service namespace, choose whether your value or the agent's wins, and find the agents that disagree.
order: 50
---

Otherlode reports each service separately for each [environment](/docs/server/scope), such as `prod` and `staging`. It tells two services with the same name apart by their namespace. You can set both on every agent, or set them once on the collector.

## Name the environment

Run one collector for each environment, and give each its own value:

```bash
OTHERLODE_COLLECTOR_ENVIRONMENT=prod
```

The collector fills it in on every payload whose agent named no environment. An agent that named one keeps it. To make your value win every time, for example because all your deployments share one agent configuration, add the action:

```bash
OTHERLODE_COLLECTOR_ENVIRONMENT=prod
OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION=upsert
```

After you change the environment, restart the collector and then your services. Otherlode takes a run's environment from its first payload and [keeps it for the whole run](/docs/server/scope#how-a-run-gets-its-environment).

## Give a team's services a namespace

If one collector serves one team, set the team's namespace on it:

```bash
OTHERLODE_COLLECTOR_SERVICE_NAMESPACE=payments
```

Add `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE_ACTION=upsert` to replace a namespace that an agent set. If the collector serves several teams, leave both unset, and each agent's own namespace passes through.

**Stop your services before you change the namespace.** Otherlode knows a service by its namespace and name together, so the change makes it a new service there. A run that carries on through the change arrives under the new service without the class names it sent earlier. Otherlode then holds back every zero-count claim about that service until the run expires, and a restart afterwards doesn't undo it. So stop the services, restart the collector with the new namespace, and start them again. See [Runs that lost their history](/docs/server/scope#runs-that-lost-their-history).

## The settings

| Variable | Default | Accepted values |
|---|---|---|
| `OTHERLODE_COLLECTOR_ENVIRONMENT` | Unset, so the agent's value passes through | Any UTF-8 text up to 1024 bytes |
| `OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION` | `insert` | `insert` or `upsert` |
| `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE` | Unset, so the agent's value passes through | Any UTF-8 text up to 1024 bytes, except `.` and `..` |
| `OTHERLODE_COLLECTOR_SERVICE_NAMESPACE_ACTION` | `insert` | `insert` or `upsert` |

`insert` fills in a missing value, and `upsert` always writes yours. The collector reads the settings at startup and trims spaces around them. It doesn't start on a value it can't use, or on an action with no value to go with it. [Troubleshooting](troubleshooting#the-environment-namespace-or-redaction-settings-are-wrong) lists the errors.

At startup it logs `stamping environment on ingested payloads` or `stamping service namespace on ingested payloads`, with the value and the action.

## Watch for mismatches

A mismatch is a payload whose agent named a different value from the collector's. With `insert`, the agent's value stays, and its service shows up in Otherlode where you may not expect it. With `upsert`, the collector replaces the value. Both cases are counted on `/metrics`:

| Counter | Counts |
|---|---|
| `otherlode_collector_environment_mismatch_total` | Payloads whose environment differs from the collector's |
| `otherlode_collector_namespace_mismatch_total` | Payloads whose namespace differs from the collector's |

These count payloads, so one agent that disagrees adds at least one at every flush. To find the agent, look for this warning. The collector logs it the first time a service sends a given value, and at `DEBUG` after that:

```text
{"time":"...","level":"WARN","msg":"agent environment does not match the collector's configured environment","namespace":"payments","service":"demo","instance":"i1","run":"r1","payload":"deltas","agent_environment":"Staging","collector_environment":"prod","action":"insert"}
```

The line for a namespace says `agent namespace does not match the collector's configured namespace`, with `agent_namespace` and `collector_namespace`.

Spaces around the agent's value never cause a mismatch, and a value of only spaces counts as missing. Upper and lower case matter for a namespace. They don't for an environment, since Otherlode reads `Prod` and `prod` as the same one.

## Handle test runs

An agent with [`testRun`](/docs/agent/test-runs) on reports the environment `test`, unless you gave it another. A collector with an environment of its own sees that as a mismatch:

- With `insert`, the run keeps `test`.
- With `upsert`, the run gets the collector's environment. It still doesn't count towards production, because every payload also says that it is from a test run, and the collector never changes that.

Either way each payload adds to the mismatch counter. To avoid that, send your test runs through a collector with no environment set.
