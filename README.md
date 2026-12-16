# OmniQuota

![OmniQuota Server · Share quota by profile](docs/assets/cover.gif)

**Show your CLIProxyAPI users how much subscription quota is left and when it resets.** Run OmniQuota alongside CLIProxyAPI v8, choose which accounts to share, and display the results in [OmniQuota for Orca](https://github.com/StixHub/omniquota-orca) or any HTTP client.

If three people share one Codex subscription with 73% left this week, all three see the same 73%. This measures the subscription window. It does not track personal spending by API key or estimate how many prompts remain.

- **Using someone else’s proxy?** Ask the operator for the OmniQuota URL and a supported key. [Install the Orca plugin](https://github.com/StixHub/omniquota-orca#install-from-a-local-folder). You can skip the server setup.
- **Running CLIProxyAPI?** Install OmniQuota once on a host that can reach the private management API. Your existing model requests continue going directly to CLIProxyAPI.

## How it works

OmniQuota polls selected OAuth accounts through CLIProxyAPI, caches the latest measurements in memory and serves `GET /v1/quota`. The management key stays on the server. You decide what each reader sees.

| View | What readers see |
| --- | --- |
| Aggregate | One percentage per compatible quota window. Choose mean, weighted mean, minimum or maximum. |
| Anonymous | Individual percentages under labels such as A and B. |
| Aliases | Friendly account names and percentages. |
| Detailed | Aliases and any explicitly enabled fields such as name, email or plan. |

[Codex, Claude, Gemini and Antigravity](docs/providers.md) expose different limits. For existing CPA Manager Plus installations, [CPAMP mode](docs/configuration.md#keep-an-existing-cpamp-setup) reads Codex snapshots. Direct mode works without a manager.

## Connect CLIProxyAPI

This example shares one Codex account. Use Go 1.27.5 from the repository root or follow the [Docker Compose instructions](docs/configuration.md#run-direct-mode-with-docker-compose).

### 1. Find the account

Copy the [starter configuration](docs/cliproxyapi.yaml) into a new installation. Keep your existing config if you already have one.

```sh
cp -n docs/cliproxyapi.yaml config.yaml
```

Set `source` to your CLIProxyAPI base URL. The example uses `http://127.0.0.1:8317` on the same host. Use private HTTPS elsewhere. Omit endpoint suffixes such as `/v1` or `/v8/management`.

Provide the CLIProxyAPI management key as `OMNI_MANAGEMENT` through your service environment or secret manager. Then run discovery.

```sh
go run ./cmd/omniquota -config config.yaml -discover
```

Find the intended Codex entry in the output. Set `PRIMARY_ID` in the same environment to the selector value printed in its comment, without the surrounding quotes. Discovery only lists candidates. Verify the selection before sharing access.

### 2. Choose who can read the quota

- **Dedicated quota key** — Keep the sample as written. Set `QUOTA_KEY` to a new random secret and give it to the intended reader. Use [separate profiles](docs/configuration.md#start-with-cliproxyapi) for different audiences.
- **Existing CLIProxyAPI keys** — Replace the entire `clients` block with the single top-level line below. No separate quota key is required. **Every valid proxy client** gets the same aggregate view. Use this only when clients trust OmniQuota with their proxy keys. [How validation works](docs/configuration.md#optional-cliproxyapi-client-authentication).

```yaml
cliproxyapi_client_profile: shared
```

### 3. Start the server and connect Orca

```sh
go run ./cmd/omniquota -config config.yaml
```

In **OmniQuota for Orca**, enter `http://127.0.0.1:28417` if Orca runs on the same machine, supply the key from step 2 and choose **Connect**. For remote users, expose only the quota endpoint through a trusted HTTPS reverse proxy and share its base URL. Keep the management API private.

The first poll starts immediately. A weekly window with `remaining_percent: 73` appears as **73% left** or **27% used**. Zero means exhausted. A missing measurement appears as **N/A**. See the [API reference](docs/api.md) for reset times and stale readings.

## Troubleshooting

| Symptom | First check |
| --- | --- |
| Address in use | Check which service is using port 28417. |
| 401 | Check the Bearer key and profile mapping. A management key is private to the server. |
| 503 | Retry after the first poll. If it persists, check source reachability, authentication and server logs. |
| Missing or stale values | Check selector identity, measurement age, reset time and whether all accounts have compatible windows. |

## Optional demo and development

Want to preview the sidebar or compare profiles before connecting a subscription? [Run the isolated demo](examples/README.md#try-it-on-loopback) with synthetic data.

Run `go test ./...` and `go vet ./...`. CI runs portable tests on Linux, macOS and Windows, with formatting, module, race, Compose and image checks on Linux. The [CPAMP integration test](examples/README.md) is opt-in. The default suite needs no provider account.

[Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE) · [Third-party notices](docs/THIRD_PARTY_NOTICES.md)
