# OmniQuota

![OmniQuota Server · Share quota by profile](docs/assets/cover.gif)

[![Checks](https://github.com/StixHub/omniquota/actions/workflows/ci.yml/badge.svg)](https://github.com/StixHub/omniquota/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/StixHub/omniquota)](https://github.com/StixHub/omniquota/releases/latest) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE) [![GHCR](https://img.shields.io/badge/container-GHCR-2088ff)](https://github.com/StixHub/omniquota/pkgs/container/omniquota)

**Show your CLIProxyAPI users how much subscription quota is left and when it resets.** Run OmniQuota alongside CLIProxyAPI v8, choose which accounts to share, and display the results in [OmniQuota for Orca](https://github.com/StixHub/omniquota-orca), [T3 Code](docs/api.md#t3-code) or any HTTP client.

If three people share one Codex subscription with 73% left this week, all three see the same 73%. This measures the subscription window. It does not track personal spending by API key or estimate how many prompts remain.

- **Using someone else’s proxy?** Ask the operator for the OmniQuota URL and a supported key. [Install the Orca plugin](https://github.com/StixHub/omniquota-orca#install-in-orca). You can skip the server setup.
- **Running CLIProxyAPI?** Install OmniQuota once on a host that can reach the private management API. Your existing model requests continue going directly to CLIProxyAPI.

## Connect CLIProxyAPI

On the machine running CLIProxyAPI, use Git, Bash, curl and Docker with the Compose plugin.
The installer downloads the versioned checkout into a new `omniquota` directory and tries the release image by digest. If unavailable, it builds the image locally.

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/StixHub/omniquota/main/install.sh)
```

[Review the installer](install.sh) or [download the standalone binaries and checksums](https://github.com/StixHub/omniquota/releases/latest).

1. Press **Enter** for `http://127.0.0.1:8317` or enter the private HTTPS base URL of your proxy.
2. Enter the CLIProxyAPI management key at the hidden prompt. A single supported subscription is selected automatically. If several appear, choose one by number.
3. Press **Enter** to use existing CLIProxyAPI keys. **Every valid proxy client** can see the selected subscription’s remaining quota and reset time. Choose **2** to restrict access to holders of a separate quota key.

Open [OmniQuota for Orca](https://github.com/StixHub/omniquota-orca) and enter `http://127.0.0.1:28417` on the same host. Use your existing proxy client key with a trusted OmniQuota server. For option 2, run `bash omniquota/setup.sh key` in a private terminal to get the dedicated key. Keep the management key on the server.

Already installed? Run `bash setup.sh` from the existing folder. It keeps your account and access settings.

**Linux** supports the local setup with host networking. On **Docker Desktop**, enable host networking for a loopback proxy or use a private HTTPS source. For remote readers, put `/v1/quota` behind a trusted HTTPS reverse proxy and share its base URL.

[Manage your installation](docs/configuration.md#manage-a-quick-install) · [Multiple accounts and profiles](docs/configuration.md#start-with-cliproxyapi) · [Manual setup with Go](docs/configuration.md#manual-setup-with-go)

## How it works

OmniQuota polls selected OAuth accounts through CLIProxyAPI, caches the latest measurements in memory and serves `GET /v1/quota`. The management key stays on the server. You decide what each reader sees.

| View | What readers see |
| --- | --- |
| Aggregate | One percentage per compatible quota window. Choose mean, weighted mean, minimum or maximum. |
| Anonymous | Individual percentages under labels such as A and B. |
| Aliases | Friendly account names and percentages. |
| Detailed | Aliases and any explicitly enabled fields such as name, email or plan. |

[Codex, Claude, Antigravity and OpenCode Go](docs/providers.md) expose different limits. For existing CPA Manager Plus installations, [CPAMP mode](docs/configuration.md#keep-an-existing-cpamp-setup) reads Codex snapshots. Direct mode works without a manager.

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
