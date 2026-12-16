# Local OmniQuota demo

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
this repository as `orca-omniquota`. After the seed step, run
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
