# OmniQuota

OmniQuota serves subscription quota snapshots to clients such as Orca.
It reads Codex observations from CPA Manager Plus (CPAMP) and gives each
Bearer key a server-defined view. It stores readings in memory and only
uses the panel's snapshot query endpoint. It does not manage accounts or
measure an individual proxy client's spending.

## Local demo

Use Go 1.27.5 and a disposable CPAMP instance on loopback. Follow the
[demo instructions](examples/README.md) to start and seed CPAMP with
synthetic observations. All example keys are public. Use them only for
this demo.

From the repository root, start the server in one shell.

```sh
set -a
. ./examples/demo.env
set +a
go run ./cmd/omniquota -config examples/demo.yaml
```

In a second shell, request the mean of the two weekly observations.

```sh
curl -fsS --retry 2 -H 'Authorization: Bearer demo-only-aggregate-key' \
  http://127.0.0.1:28417/v1/quota
```

Expect 50% while the 80% and 20% readings are fresh. A cold start may
briefly return 503. See [API v1](docs/api.md) for all fields and states.
Stop the server with Ctrl+C.

### Docker Desktop

With the same demo panel running, use Compose in place of the Go process.

```sh
docker compose up --build -d
curl -fsS --retry 3 --retry-connrefused \
  -H 'Authorization: Bearer demo-only-aggregate-key' \
  http://127.0.0.1:28417/v1/quota
docker compose down
```

Compose uses [container.yaml](docs/container.yaml) to reach CPAMP at
`host.docker.internal:28317`. The process binds port 28417 inside the
container. Docker publishes it only on host loopback. Override
`OMNIQUOTA_PORT` for another host port, `OMNIQUOTA_CONFIG` for a different
read-only YAML file and `OMNIQUOTA_ENV_FILE` for the container environment.
The config must be readable by UID 65532. To build just the image, run
`docker build -t omniquota:local .`.

## Configuration

Start with [demo.yaml](examples/demo.yaml). Load exactly one YAML document
with string scalars. Quote numeric-looking names and labels. Unknown fields,
anchors, duplicate assignments, invalid references and missing secrets stop
startup. The process reads the file and environment once. Restart after
changing a policy or removing a client key. Restarting clears the cache.

| Setting | Meaning |
| --- | --- |
| listen | Default `127.0.0.1:28417` |
| source | CPAMP base URL without credentials, query or fragment |
| panel_key_env | Environment variable holding the panel Bearer key |
| refresh_interval | Delay after each completed query, default `60s`, minimum `1s` |
| max_age | Positive duration since measurement, default `15m` |
| accounts | Map of private IDs to Codex accounts |
| profiles | Map of profile names to mode, accounts and optional fields |
| clients | List of unique `key_env` and `profile` assignments |

Each account has `provider: codex` and `selector_env`. The named variable
contains a JSON object with both `auth_account_id_snapshot` (workspace ID)
and `account_snapshot` (ASCII member email). The pair must be unique.
See the [synthetic
environment](examples/demo.env). Verify that selectors identify the
intended accounts before sharing access. On every poll the adapter checks
the returned CPAMP v3 member key against both configured values. Unknown
identity formats or mismatched identities produce no new readings. The
last verified reading may remain visible as stale until its known reset.
Set `alias`, `name` and `email` on the account where needed.

Each profile must list distinct account IDs. Unlisted accounts stay hidden.
Optional `fields` default to an empty list. Choose neutral profile labels
and public aliases carefully because clients see them literally.

| Mode | Required display data | Allowed fields |
| --- | --- | --- |
| aggregate | None | reset_at |
| anonymous | Unique profile labels such as `labels: {alpha: A, beta: B}` | reset_at |
| aliases | Unique account aliases | reset_at, plan |
| detailed | Unique account aliases | reset_at, plan, status, name, email |

Give each client a dedicated quota key, distinct from the panel key. Anyone
sharing a key sees the same profile. Keep real keys, selectors and private
configuration out of Git. The HTTP server has no built-in TLS. Keep the demo
on loopback and use HTTPS for traffic across untrusted networks. Only the
server needs private panel access.

## Checks

```sh
go mod tidy -diff
go vet ./...
go test -race ./...
docker compose config --quiet
docker build -t omniquota:local .
```

The optional [CPAMP integration test](examples/README.md) requires seeded
local data. Default tests use synthetic fixtures and local HTTP test servers.

## License

[MIT](LICENSE). See [third-party notices](docs/THIRD_PARTY_NOTICES.md).
