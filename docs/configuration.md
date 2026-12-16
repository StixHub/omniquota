# Configure OmniQuota

Keep the YAML file private and writable only by trusted operators. It controls
where OmniQuota sends credentials and which accounts each reader can see.
Set secrets and selectors in the server process environment. Keep them out of
source control, command arguments, screenshots and request logs. Use HTTPS
for remote clients through a trusted reverse proxy. The built-in listener
serves plain HTTP on `127.0.0.1:28417` by default.

## Start with CLIProxyAPI

Set `OMNI_MANAGEMENT` to your management key in the server environment.
Start a private `config.yaml` with these three settings.

```yaml
source_type: cliproxyapi
source: https://proxy.example.invalid
panel_key_env: OMNI_MANAGEMENT
```

Replace the example URL with your trusted CLIProxyAPI base URL. Use HTTPS
outside loopback. Omit management and client endpoint suffixes, credentials,
queries and fragments. Run discovery once from the repository root.

```sh
go run ./cmd/omniquota -config config.yaml -discover
```

Discovery prints an `accounts` mapping and exits. Each comment shows a
suggested environment assignment for the opaque selector. Copy only the
entries you want, and set each corresponding variable in the environment.
A YAML comment cannot set an environment variable. You can rename the local
account and its variable as long as their references agree. Verify the
selector before sharing a profile. Opaque identifiers can still link records
across runs. Discovery does not edit your file or grant access.

For example, after selecting two Codex entries, set `BLUE_ID` and `GREEN_ID`
to their respective selectors. Generate a separate high-entropy quota key
for each client and set `TEAM_KEY` and `OWNER_KEY`. Append the following
mapping to the original three settings, replacing any generated accounts block.

```yaml
accounts:
  blue: {provider: codex, selector_env: BLUE_ID, alias: Blue, weight: 3}
  green: {provider: codex, selector_env: GREEN_ID, alias: Green, weight: 1}
profiles:
  team:
    mode: aggregate
    method: weighted
    accounts: [blue, green]
    fields: [reset_at]
  owner:
    mode: aliases
    accounts: [blue, green]
    fields: [reset_at, plan]
clients:
  - {key_env: TEAM_KEY, profile: team}
  - {key_env: OWNER_KEY, profile: owner}
```

For one account, omit green from both lists and remove its entry. Omit
`method` and weights to use the default mean. Run the server with
`go run ./cmd/omniquota -config config.yaml`. The first poll starts immediately.
Polling checks the current inventory and requests readings only for configured
targets. Newly discovered accounts stay outside existing profiles. Supported
provider IDs are `codex`, `claude`, `gemini` and `antigravity`. See the
[provider notes](providers.md) for limitations.

## Keep an existing CPAMP setup

Omit `source_type` or use `cpamp`. Set `source` to the CPAMP base URL and
`panel_key_env` to the variable holding the panel key. CPAMP v1.14.12 supports
Codex snapshots here. Each `selector_env` variable contains a JSON object,
such as `{"auth_account_id_snapshot":"workspace","account_snapshot":"member@example.invalid"}`.
Use a unique workspace and member pair. The adapter verifies the returned
member identity on each poll. See the [complete demo](../examples/demo.yaml)
and its [synthetic environment](../examples/demo.env).

## Profiles and timing

Use one YAML document with string scalars except for numeric account weights.
Quote numeric-looking labels. Unknown fields, duplicate assignments, anchors,
missing credentials and invalid references fail validation. Each profile must
explicitly list distinct configured accounts. Fields default to an empty list.

| Mode | Required display data | Optional fields |
| --- | --- | --- |
| aggregate | None | reset_at |
| anonymous | Unique profile labels, e.g. `labels: {blue: A, green: B}` | reset_at |
| aliases | Unique account aliases | reset_at, plan |
| detailed | Unique account aliases | reset_at, plan, name, email, status |

Clients see labels literally. Choose neutral labels for anonymous views.
Set optional `name` and `email` on accounts. Aggregate profiles accept
`method: mean`, `weighted`, `min` or `max`. The default mean needs a shared
known plan for multiple accounts per provider. Weighted profiles require
every member to have a finite weight from 0.000000001 through 1000000000.
Use relative capacities in the same unit. The example assumes Blue has
three times Green's capacity for each shared window. OmniQuota never infers
capacity from a plan name or price. If that ratio varies across scopes, use
individual readings or a minimum or maximum. See [API v1](api.md).

Set top-level `refresh_interval` to the delay after each completed poll
(default `1m`, minimum `1s`). Set `max_age` to a positive measurement age
(default `15m`). A longer interval can leave readings stale between polls.

## Optional CLIProxyAPI client authentication

The installer offers existing proxy keys first. Manual YAML configurations require explicit opt-in. To give **every valid proxy client**
one shared aggregate view, add `cliproxyapi_client_profile: team` at the
top level of a direct configuration. Choose a narrow aggregate profile.
Even an aggregate can reveal an individual limit if only one member contributes.
Never reuse a management or proxy key as a dedicated quota key.

This option entrusts OmniQuota with credentials that may also authorize model
usage. Enable it only when clients trust both servers. Dedicated keys match
locally first. For other eligible Bearer tokens OmniQuota checks that an
unauthenticated GET to the configured source's `/v1/models` returns 401,
then requests the same endpoint with the supplied Bearer token. It requires a
200 model list, follows no redirects and caches no approvals. It never requests
a list of keys. The two requests share a four-second deadline. A proxy with
open model listing or an incompatible response cannot authenticate clients.
The first enabled authentication URL stays fixed for the process lifetime.

## Reload safely

Write a complete replacement file and rename it over the configured path.
OmniQuota checks file contents every five seconds. On Unix, send SIGHUP to
the server process to force an immediate reread. With containers, mount a
directory if atomic replacements need to be visible inside the container.

A valid reload swaps all profiles, credentials and polling state together.
The new cache starts empty, so clients can briefly receive 503. Polls from
the previous configuration cannot populate it. Remove a client entry to
revoke its key or use `clients: []` to remove every dedicated client. Remove
`cliproxyapi_client_profile` as well to disable proxy access. Removed dedicated
keys stay excluded from proxy authentication until restart.

An unreadable or invalid replacement leaves the previous policy active,
including its keys. Check the log for a successful reload before relying on
revocation. Restart for changes to `listen`, the pinned client authentication
URL or inherited environment values. To rotate credentials without restarting,
preload separate environment variables and switch the YAML references.

## Run direct mode with Docker Compose

Use these commands from the repository root with Docker Compose. Plain
`docker compose up` uses the legacy CPAMP example when no overrides are set.
Keep both overrides below in the same shell for this installation.

1. Copy the [direct template](cliproxyapi.yaml) to a new `config.yaml`.
   Set `source` to a private HTTPS base URL reachable from the container.
   Container loopback points back to the container itself. If CLIProxyAPI
   only listens on host loopback, use the [host setup](#manual-setup-with-go).
2. Add `listen: 0.0.0.0:28417` at the top level. Compose publishes the
   port only on the host's loopback interface. The container runs as UID
   65532 and needs read access to the YAML file.
3. Create a private `quota.env` file with one assignment per line. Start with
   `OMNI_MANAGEMENT` set to the CLIProxyAPI management key. Keep this file
   outside Git and restrict its permissions to your user.

```sh
export OMNIQUOTA_CONFIG=./config.yaml
export OMNIQUOTA_ENV_FILE=./quota.env
docker compose build omniquota
docker compose run --rm omniquota -config /config.yaml -discover
```

Set `PRIMARY_ID` in `quota.env` to the chosen Codex selector. Add a dedicated
`QUOTA_KEY` or [enable existing client keys](#2-choose-who-can-read-the-quota).
Use the same environment file and YAML overrides whenever you recreate the service.

```sh
docker compose up -d omniquota
docker compose logs omniquota
```

[Connect Orca](#3-start-the-server-and-connect-orca) to the host's
quota endpoint. Recreate the container after changing environment values.
Run `docker compose down` with the same overrides to stop this setup.


## Manage a quick install

[Run the installer](../README.md#connect-cliproxyapi) from a trusted checkout on the Docker host. Use a current Docker Compose plugin with `up --wait` and `--wait-timeout`. The first run pulls a pinned release image or builds locally, discovers accounts and saves one fixed selector. Later runs reuse it even if the proxy adds or reorders accounts. If several accounts use the same provider, match the displayed selector prefix against a known discovery result or cancel and use the manual setup.

| Command from the repository root | Result |
| --- | --- |
| `bash setup.sh` | Install or restart the saved configuration |
| `bash setup.sh key` | Print only the dedicated quota key to your terminal |
| `bash setup.sh logs` | Show recent service logs |
| `bash setup.sh stop` | Stop and remove the container while keeping settings |
| `docker compose -f .omniquota/compose.yaml up -d --build` | Rebuild a source installation after pulling changes |

The installer creates a separate Compose project named `omniquota-quick`.
Its private `.omniquota/` folder holds the Compose file, `config.yaml` and
`server.env`. The environment file contains the management key, selector
and any generated client key in plaintext with owner-only permissions.
Keep the folder private. Docker administrators can see container environment
values. Avoid sharing Compose configuration output. Use the generated Compose
file for this installation. The root Compose file serves the older CPAMP setup.

The local source option shares the host network namespace and binds OmniQuota
to loopback. The HTTPS option uses a separate container network with the port
published on host loopback. With a dedicated key, setup verifies a fresh quota response.
For the default proxy client access, setup checks that the endpoint requires authentication.
Confirm the actual reading in Orca. The installer never asks for a proxy client key.

For an image-based upgrade, use the new release’s `image.txt` digest in the generated Compose image reference and run `bash setup.sh`. Keep the old digest for rollback.

To switch accounts or access modes, stop the service, move `.omniquota/`
to a private location outside the repository and rerun setup. For advanced
profiles, edit the saved config and environment file, then recreate the service.
The installer checks the original single-account profile. Use Compose directly
after customizing the profile or listener.

## Manual setup with Go

Use Go 1.27.5 from the repository root. This example shares one Codex account.

### 1. Find the account

Copy the [starter configuration](cliproxyapi.yaml) into a new installation. Keep your existing config if you already have one.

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

- **Dedicated quota key** — Keep the sample as written. Set `QUOTA_KEY` to a new random secret and give it to the intended reader. Use [separate profiles](configuration.md#start-with-cliproxyapi) for different audiences.
- **Existing CLIProxyAPI keys** — Replace the entire `clients` block with the single top-level line below. No separate quota key is required. **Every valid proxy client** gets the same aggregate view. Use this only when clients trust OmniQuota with their proxy keys. [How validation works](configuration.md#optional-cliproxyapi-client-authentication).

```yaml
cliproxyapi_client_profile: shared
```

### 3. Start the server and connect Orca

```sh
go run ./cmd/omniquota -config config.yaml
```

In **OmniQuota for Orca**, enter `http://127.0.0.1:28417` if Orca runs on the same machine, supply the key from step 2 and choose **Connect**. For remote users, expose only the quota endpoint through a trusted HTTPS reverse proxy and share its base URL. Keep the management API private.

The first poll starts immediately. A weekly window with `remaining_percent: 73` appears as **73% left** or **27% used**. Zero means exhausted. A missing measurement appears as **N/A**. See the [API reference](api.md) for reset times and stale readings.
