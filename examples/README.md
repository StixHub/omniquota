# Optional demos

## Try it on loopback

**Try it without an account.** From this repository's root, start the demo with Docker Compose.

```sh
docker compose -f compose.demo.yaml up --build
```

Or, if you have Go 1.27.5, run it directly.

```sh
go run ./examples/quickstart
```

Open **OmniQuota** in the companion [OmniQuota for Orca](https://github.com/StixHub/omniquota-orca) plugin. Enter `http://127.0.0.1:28417` and `demo-only-aggregate-key`, then choose **Connect**. Or use a second terminal.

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

Press **Ctrl+C** to stop. The demo reads [demo.yaml](demo.yaml) and uses the server's cache, policy and HTTP handler with an in-memory fixture. It never contacts a panel or provider. Go may download build dependencies on first use. All demo keys are public and belong on loopback only.

## Local CPAMP demo

Run from the repository root with Docker, Python 3 and Go. All keys and
accounts here are public test values. Use only a disposable CPAMP on loopback.
If `omniquota-local-cpamp` is already running with these settings, skip this step.

```sh
docker run -d --rm --name omniquota-local-cpamp \
  -p 127.0.0.1:28317:18317 \
  -e CPA_MANAGER_ADMIN_KEY=local-synthetic-panel-only \
  -e CPA_UPSTREAM_URL=http://127.0.0.1:28318 \
  -e CPA_MANAGEMENT_KEY=local-synthetic-upstream \
  seakee/cpa-manager-plus:v1.14.12
```

Once the panel is ready, seed its local snapshots and run the integration test.

```sh
python3 examples/seed-local.py
OMNIQUOTA_LOCAL_CPAMP=1 go test -race -count=1 -v ./internal/cpamp ./internal/quota
```

The Python script writes five synthetic weekly Codex snapshots and reads them
back from port 28317. Rerun it before testing because readings expire. The
Go test only queries snapshots and calls `quota.View` directly. Without the
environment flag, Go skips the local integration test.

Alpha and beta have 80% and 20% left. A hidden 0% account resets earlier
and must leave every view unchanged. The test also queries a missing account
(unknown window, zero seconds and a null percentage), an hour-old observation
(stale, 30%) and a different plan (Plus). Pairing any of these three with
alpha makes the aggregate unavailable.

## HTTP demo

For an automated end-to-end check, place the Orca plugin checkout next to
this repository as `omniquota-orca`. After the seed step, run
`sh examples/check-client.sh` with Node 24+ installed. Optionally pass the
plugin directory as the first argument. The script starts a temporary server
on loopback and exercises the plugin HTTP client and status formatter in
Node for every profile. It does not install the plugin or launch Orca.

Load the synthetic client keys and JSON selectors into the shell that will
start OmniQuota. Use `examples/demo.yaml` as its configuration.

```sh
set -a
. ./examples/demo.env
set +a
```

With OmniQuota listening on loopback, load the same variables in a second
shell and request the four profiles in order.

```sh
. ./examples/demo.env
for key in "$DEMO_AGGREGATE" "$DEMO_ANONYMOUS" "$DEMO_ALIASES" "$DEMO_DETAILED"
do
  curl -fsS -H "Authorization: Bearer $key" http://127.0.0.1:28417/v1/quota
  printf '\n'
done
```

Expect a 50% mean with the nearest visible reset, labels A/B, aliases Blue/Red,
then aliases with configured names and email addresses, plan, status and
reset times. Only the server uses the panel key.

### Docker Compose with CPAMP

The existing Compose setup targets a separately [seeded CPAMP demo](#local-cpamp-demo) on Docker Desktop at `host.docker.internal:28317`. Stop the quickstart first to free the port.

```sh
docker compose up --build -d
docker compose logs omniquota
docker compose down
```

Check the API before running the last command. Compose publishes only on host loopback. Override `OMNIQUOTA_PORT` for another host port, `OMNIQUOTA_CONFIG` for a read-only YAML file and `OMNIQUOTA_ENV_FILE` for the container environment. Use [container.yaml](../docs/container.yaml) as a networking example. The container listens on `0.0.0.0:28417` internally and UID 65532 must be able to read the file. Recreate the container after changing environment values.
