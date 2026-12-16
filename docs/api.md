# OmniQuota HTTP API v1

Send `GET /v1/quota` with exactly one `Authorization: Bearer <quota-key>` header.
The key fixes one profile on the server. See [configuration](configuration.md) for the optional shared CLIProxyAPI client profile. Query parameters have no effect.
All responses carry `Cache-Control: no-store`. Clients should discard old data
when the server or credentials change and on authorization failure.

| HTTP | Meaning |
| --- | --- |
| 200 | JSON snapshot, possibly with unavailable items |
| 401 | Missing, invalid or revoked key |
| 404 | Unknown path |
| 405 | Method other than GET |
| 503 | Cold cache, policy change, authentication service unavailable or encoding failure |

Errors are plain text. A successful response contains integer `version: 1`,
the profile `mode` and an `items` array. See the [aggregate example](examples/aggregate.json).

| Item field | Meaning |
| --- | --- |
| provider, scope | Provider ID (codex, claude, gemini, antigravity) and a provider-specific quota scope such as main, spark or a model ID |
| window_seconds | Integer duration. Zero means unknown, including the main placeholder for an account with no windows |
| remaining_percent | Number from 0 to 100 or null when unavailable. Zero means exhausted |
| state | fresh, stale or unavailable |
| observed_at | UTC RFC 3339 measurement time, omitted if unavailable |
| reset_at | Optional UTC RFC 3339 cycle end, omitted if unknown or unavailable |
| method | mean, weighted, min or max in aggregate mode. Omitted on individual items |
| label | Profile label in anonymous, account alias in aliases and detailed |
| plan | Optional recognized subscription plan |
| name, email | Optional owner-configured account metadata |
| status | Optional copy of the measurement state |

Optional fields are omitted when empty. Labels can recur across windows.
Group by provider, scope and duration. Individual results also need the label.
An aggregate requires exactly one fresh percentage from every allowed account
for that provider in the same scope and duration. Missing, stale, invalid or
duplicate contributions make that group unavailable. Different providers,
scopes and durations never combine. Results are rounded to two decimal places.

| Method | Meaning | Example with 80% and 20% |
| --- | --- | --- |
| mean | Arithmetic mean. Multiple accounts must share one known plan | 50% |
| weighted | Sum of percentage times capacity divided by total capacity | 65% with weights 3 and 1 |
| min | Lowest remaining percentage | 20% |
| max | Highest remaining percentage | 80% |

Weighted and extreme values can span different or undisclosed plans. A weight
is a configured relative capacity. Neither weights nor contributing identities
appear in the aggregate. Min and max describe individual extremes within a
group and do not estimate pooled capacity.

The timestamp is the oldest contributing observation. When every reset is
known and disclosure is enabled, the earliest reset means **one window**
will refresh then. Never assume a reset restores 100%.

A source stale flag applies immediately. An observation older than
`max_age` is stale even when the last poll succeeded. A failed poll marks
the previous snapshot stale. A window missing from a successful poll can
retain its previous stale value until its known reset. Individual views can
show stale percentages. At a known reset, clients should show unavailable
until the next measurement. An empty poll with no usable prior measurements yields unavailable
items. A quota request never triggers a provider refresh. Optional proxy
authentication checks the client API separately.
