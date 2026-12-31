# Direct provider quota

Use direct mode with a trusted CLIProxyAPI v8 server when you want OmniQuota
to poll upstream subscriptions. CPAMP remains the default for existing
installations and reads stored Codex snapshots. Neither mode measures the
spending of an individual proxy client.

## Discover accounts

Set the management key in the server environment. Start with a minimal
configuration like this one for a local instance.

```yaml
source_type: cliproxyapi
source: http://127.0.0.1:8317
panel_key_env: OMNIQUOTA_MANAGEMENT_KEY
```

Run `go run ./cmd/omniquota -config config.yaml -discover`. Copy the desired
account entries into your configuration, set their selector variables from
the generated comments and assign the local account names to profiles.
See the [configuration guide](configuration.md) for the rest of the configuration.

Discovery lists enabled OAuth entries with unique indices. Each selector
is a SHA-256 digest of the provider, credential index and available identity
metadata (email, workspace and project). Selectors confer no access. Keep
them stable across polls by leaving the credential and its location intact.
Moving a file or changing its identity can require discovery again. If the
proxy omits identity metadata, replacement at the same index can be
indistinguishable. Verify the mapping after replacing accounts. For several
indistinguishable accounts, compare discovery results as you add accounts.

## What the server reads

The adapter uses two routes from the [CLIProxyAPI v8.1.20 management guide](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.20/docs/management-api-v8.md).

- `GET /v8/management/credentials` returns the `files` inventory. Discovery
  stops here. Every poll checks it again before selecting configured accounts.
- `POST /v8/management/requests/api-call` runs one fixed quota operation per
  selected account. The proxy resolves `auth_index` and substitutes the
  provider token inside the authorization header. OmniQuota checks both
  HTTP status and the relay's `status_code`, then parses the JSON string in
  `body`. A provider may rate-limit these calls. The proxy can refresh OAuth
  credentials during resolution.

Keep management access private. Use HTTPS beyond loopback. The management
key has broader permissions than quota access. Never give it to the Orca
plugin. The inventory may contain sensitive metadata. OmniQuota discards unneeded fields, never downloads credential
files and does not log response bodies. The adapter does not invoke arbitrary
quota plugins, run model completions, claim resets or follow management
redirects. Quota readings come from the cache. Clients cannot supply a quota URL.

| Provider | Fixed upstream operation | Readings |
| --- | --- | --- |
| OpenCode Go | GET `opencode.ai/inference/go/v1/usage` | Five-hour, weekly and monthly subscription usage. See [setup](#opencode-go). |
| Codex | GET `chatgpt.com/backend-api/wham/usage` | Main, code review and recognized Spark windows. Each uses its own `limit_window_seconds`. A reported individual monthly percentage can stand alone when both main windows are absent. |
| Claude | GET `api.anthropic.com/api/oauth/usage` | Five-hour and seven-day utilization, including separate weekly Opus, Sonnet, Fable, Cowork and OAuth app limits when reported. |
| Antigravity | GET `aicode.googleapis.com/v1alpha:fetchQuotaStatus` | Model buckets and enabled summary pools. Pool identifiers and unrecognized model families use stable hashed labels. Explicit window durations are preserved. Absolute amounts alone yield no percentage. |

A zero percentage means exhausted. Missing or invalid values stay unknown.
Codex uses Unix reset seconds, with a relative countdown as fallback.
Claude and Antigravity resets use RFC 3339. An unknown duration is zero, even
when a reset time is available. The next reset alone cannot establish
the full cycle length. Unknown model names and free-form descriptions
are never promoted to main model quotas. Only recognized Codex plan names
are exposed, subject to profile policy. Multi-account arithmetic means
require a known matching plan.

The observation time is when OmniQuota started the successful provider
request. The proxy's inventory timestamp and routing cooldowns are not
measurements. The adapter permits four concurrent requests, with a ten-second
timeout and an 8 MiB response limit per management call. A failed account
does not invalidate successful peers. Missing or disabled entries contribute
no new readings. The cache may show a previous reading as stale until its
known reset. A failed inventory poll marks the whole prior snapshot stale.
See [API v1](api.md) for display and aggregation rules.

## Verification and limits

| Source | Verification | Setup notes |
| --- | --- | --- |
| Codex via CLIProxyAPI v8.1.20 | Live weekly quota and proxy client authentication | Select the OAuth account returned by discovery. |
| Codex via CPA Manager Plus v1.14.12 | Live snapshot and local integration tests | Match the workspace and member. |
| Claude | Response fixtures | Subscriptions can expose different weekly sublimits. |
| Antigravity | Response fixtures | Use the personal AI Code endpoint. |

Run `go test -race ./internal/direct` to exercise the provider fixtures.
For a new account, compare one individual reading and its reset with the
provider dashboard before including that account in an aggregate.

- The v8.1.20 route table and management handlers establish the inventory,
  relay and token substitution contracts. Home mode disables local management.
- [Orca usage tracking](https://orca.dev/docs/agents/usage-tracking) and the
  Orca Desktop 1.4.311 implementation informed the Codex and Claude
  operations. Model-specific variants, including Spark and Claude weekly
  sublimits, depend on the upstream response. The adapter does not convert
  credit balances into percentages.
- Antigravity uses the [CLIProxyAPI AI Code SDK reader](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.20/sdk/auth/antigravity_models.go)
  and accepts camelCase and snake_case fields with numeric or quoted
  fractions. Support for a given OAuth grant is
  inferred. The adapter does not run the local Antigravity CLI, select a
  business endpoint or provision a quota project. Accounts requiring those
  steps may have no readings.

## OpenCode Go

Use the [OpenCode Go usage API](https://opencode.ai/docs/console/go/) through
the v8 management relay. The proxy substitutes the key and returns subscription
meters shared across models. A monthly reading has scope `monthly` and
`window_seconds: 0` because billing cycles vary in length.

Config-backed API keys are outside OAuth discovery. In the private CLIProxyAPI
management interface, find the OpenCode Go entry under OpenAI compatibility.
Verify its upstream URL and set `GO_INDEX` to that key's 16-character lowercase
hexadecimal `auth_index`. Keep the actual key in the proxy. The index selects
which credential the relay sends to OpenCode, so never use another provider's
index. Recheck it after rotating keys or changing the upstream configuration.
OmniQuota does not fetch the proxy's full configuration.

For a direct installation with an existing Codex selector, use the following
accounts and profile. Everyone with a valid client key sees both subscriptions.

```yaml
accounts:
  first: {provider: codex, selector_env: CODEX_SELECTOR}
  second: {provider: opencode-go, selector_env: GO_INDEX}
profiles:
  shared:
    mode: aggregate
    accounts: [first, second]
    fields: [reset_at]
    t3:
      codex: {label: Codex, provider_instance_id: codex}
      opencode-go: {label: OpenCode Go, provider_instance_id: opencode}
cliproxyapi_client_profile: shared
```

See [T3 Code setup](api.md#t3-code) for the alternative HTTP format.
