# OmniQuota

![OmniQuota Server · Share quota by profile](docs/assets/cover.gif)

Give each teammate a view of subscription limits without handing out management access. OmniQuota reads quota into memory and serves **GET /v1/quota** to Orca and other Bearer clients. A profile decides which accounts and fields leave the server.

[Quickstart](#try-it-on-loopback) · [Providers](docs/providers.md) · [Configuration](docs/configuration.md) · [API v1](docs/api.md)

## Try it on loopback

**Try it without an account.** From this repository's root, start the demo with Docker Compose.

```sh
docker compose -f compose.demo.yaml up --build
```

Or, if you have Go 1.27.5, run it directly.

```sh
go run ./examples/quickstart
```

Open **OmniQuota** in the companion [OmniQuota for Orca](https://github.com/StixHub/orca-omniquota) plugin. Enter `http://127.0.0.1:28417` and `demo-only-aggregate-key`, then choose **Connect**. Or use a second terminal.

```sh
curl -fsS --retry 2 -H 'Authorization: Bearer demo-only-aggregate-key' http://127.0.0.1:28417/v1/quota
```

Two synthetic Codex accounts have 80% and 20% left this week. Expect **50% remaining** with `method: mean`. Switch keys to see how the same observations look under different policies.

| Public demo key | What the client sees |
| --- | --- |
| `demo-only-aggregate-key` | One weekly mean and the earliest reset |
| `demo-only-anonymous-key` | A and B, with individual percentages |
| `demo-only-aliases-key` | Blue and Red, with individual percentages |
| `demo-only-detailed-key` | Aliases, synthetic names and emails, plan, status and reset |

Press **Ctrl+C** to stop. The demo reads [demo.yaml](examples/demo.yaml) and uses the server's cache, policy and HTTP handler with an in-memory fixture. It never contacts a panel or provider. Go may download build dependencies on first use. All demo keys are public and belong on loopback only.

## Choose a source

| Source | Coverage | How it works |
| --- | --- | --- |
| CPA Manager Plus v1.14.12 (default) | Codex | Queries existing snapshots by workspace and member. Existing CPAMP YAML still works. |
| CLIProxyAPI v8 | Codex, Claude, Gemini, Antigravity | Discovers eligible accounts and requests quota through the management API. Provider availability and supported credentials vary. |
| Local quickstart | Synthetic Codex | Exercises the client API without upstream access. |

Check the [provider notes](docs/providers.md) before enabling direct polling. Quota describes a subscription window. It cannot attribute spend to an individual proxy client or predict the number of prompts left.

## Connect your own server

1. Create a private `config.yaml` using the [configuration guide](docs/configuration.md). Keep management credentials, selectors and client keys in the server environment. Start with one account and a dedicated quota key.
2. For CPAMP, follow the selector format in [demo.env](examples/demo.env) with your own values. For CLIProxyAPI, set `source_type: cliproxyapi`, `source` to the base URL and `panel_key_env` to the name of the management key variable. Run `go run ./cmd/omniquota -config config.yaml -discover`. Review the generated accounts and set the corresponding selector variables for the ones you want.
3. Assign accounts to a profile and map its name to a client key in `clients`. Begin with `aggregate` and add fields only when needed. Run `go run ./cmd/omniquota -config config.yaml` and check the response with your quota key before sharing it.

The default listener is `127.0.0.1:28417`. Terminate HTTPS at a trusted reverse proxy for remote clients. Keep the management endpoint private. Anyone holding a key can read the entire assigned profile, including any identifying labels. Rotate demo values before connecting real accounts.

### What the numbers mean

- **Aggregate** groups compatible windows by provider, scope and duration. Choose `mean` (default), `weighted`, `min` or `max`. Set positive account weights for a weighted mean. An earliest reset can belong to just one account.
- **Individual** views use anonymous labels, aliases or explicitly permitted details. They omit `method`. An alias can identify someone even if email is hidden.
- **0%** means exhausted. **null** means unavailable. A stale individual value is a previous measurement. A successful HTTP request alone does not make it fresh. See [API states](docs/api.md) for reset and aggregation rules.

### Docker Compose

The existing Compose setup targets a separately [seeded CPAMP demo](examples/README.md) on Docker Desktop at `host.docker.internal:28317`. Stop the quickstart first to free the port.

```sh
docker compose up --build -d
docker compose logs omniquota
docker compose down
```

Check the API before running the last command. Compose publishes only on host loopback. Override `OMNIQUOTA_PORT` for another host port, `OMNIQUOTA_CONFIG` for a read-only YAML file and `OMNIQUOTA_ENV_FILE` for the container environment. Use [container.yaml](docs/container.yaml) as a networking example. The container listens on `0.0.0.0:28417` internally and UID 65532 must be able to read the file. Recreate the container after changing environment values.

## Troubleshooting

| Symptom | First check |
| --- | --- |
| Address in use | Stop the other demo or Compose service on port 28417. |
| 401 | Check the Bearer key and profile mapping. A management key is private to the server. |
| 503 | Retry after the first poll. If it persists, check source reachability, authentication and server logs. |
| Missing or stale values | Check selector identity, measurement age, reset time and whether all accounts have compatible windows. |

## Development

Run `go test ./...` and `go vet ./...`. CI runs portable tests on Linux, macOS and Windows, with formatting, module, race, Compose and image checks on Linux. The [CPAMP integration test](examples/README.md) is opt-in. The default suite needs no provider account.

[Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE) · [Third-party notices](docs/THIRD_PARTY_NOTICES.md)
