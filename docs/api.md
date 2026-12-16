# OmniQuota HTTP API v1

Send `GET /v1/quota` with exactly one `Authorization: Bearer <quota-key>` header.
The key fixes one profile on the server. Query parameters have no effect.
All responses carry `Cache-Control: no-store`. Clients should discard old data
when the server or credentials change and on authorization failure.

| HTTP | Meaning |
| --- | --- |
| 200 | JSON snapshot, possibly with unavailable items |
| 401 | Missing, invalid or revoked key |
| 404 | Unknown path |
| 405 | Method other than GET |
| 503 | No successful fetch yet or response could not be encoded |

Errors are plain text. A successful response contains integer `version: 1`,
the profile `mode` and an `items` array. See the [aggregate example](examples/aggregate.json).

| Item field | Meaning |
| --- | --- |
| provider, scope | Currently codex and main or spark |
| window_seconds | Integer duration. Zero means unknown, including the main placeholder for an account with no windows |
| remaining_percent | Number from 0 to 100 or null when unavailable. Zero means exhausted |
| state | fresh, stale or unavailable |
| observed_at | UTC RFC 3339 measurement time, omitted if unavailable |
| reset_at | Optional UTC RFC 3339 cycle end, omitted if unknown or unavailable |
| method | mean in aggregate mode only |
| label | Profile label in anonymous, account alias in aliases and detailed |
| plan | Optional recognized subscription plan |
| name, email | Optional owner-configured account metadata |
| status | Optional copy of the measurement state |

Optional fields are omitted when empty. Labels can recur across windows.
Group by provider, scope and duration. Individual results also need the label.
An aggregate is the arithmetic mean of all allowed accounts for that provider
in the same window, rounded to two decimal places. For example, 80% and 20%
give 50%. All must have fresh, unambiguous readings and, for multiple
accounts, the same known plan. Otherwise the result is unavailable.
The timestamp is the oldest contributing observation. When every reset is
known and disclosure is enabled, the earliest reset means **one window**
will refresh then. Never assume a reset restores 100%.

A source stale flag applies immediately. An observation older than
`max_age` is stale even when the last poll succeeded. A failed poll marks
the previous snapshot stale. A window missing from a successful poll can
retain its previous stale value until its known reset. Individual views can
show stale percentages. At a known reset, clients should show unavailable
until the next measurement. A successful empty snapshot yields unavailable
items. No HTTP request initiates a panel refresh.
