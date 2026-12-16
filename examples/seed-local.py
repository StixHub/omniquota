"""Populate only the disposable loopback CPAMP instance in the demo."""
import json
import time
import urllib.request

URL = "http://127.0.0.1:28317/v0/management/quota-snapshots"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


local = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def post(path, body):
    req = urllib.request.Request(URL + path, json.dumps(body).encode(), {
        "Content-Type": "application/json",
        "Authorization": "Bearer local-synthetic-panel-only",
    })
    with local.open(req, timeout=5) as response:
        return json.load(response)


now = int(time.time() * 1000)
entries = []
for name, left, plan, hours in [
    ("alpha", 80, "pro", 24),
    ("beta", 20, "pro", 36),
    ("hidden", 0, "pro", 1),
    ("other", 60, "plus", 24),
    ("old", 30, "pro", 24),
]:
    end = now + hours * 3600000
    observed = now - 3600000 if name == "old" else now
    entries.append(dict(
        row_key=name, provider="codex",
        account=dict(auth_account_id_snapshot=name, account_snapshot=name + "@example.invalid"),
        windows=[dict(
            provider_window_id="weekly", window_kind="weekly", window_mode="fixed",
            model_scope_kind="family", model_scope_key="codex_main", source="response_header",
            observed_at_ms=observed, boundary_accuracy="exact", cycle_end_ms=end,
            cycle_start_ms=end - 604800000, duration_seconds=604800, remaining_percent=left,
            used_percent=100 - left, plan_type=plan,
        )],
    ))

post("", dict(entries=entries))
expected = {entry["row_key"]: entry.pop("windows")[0]["remaining_percent"] for entry in entries}
result = post("/query", dict(accounts=entries))
actual = {item["row_key"]: item["windows"][0]["remaining_percent"] for item in result["items"]}
if actual != expected:
    raise SystemExit("Local CPAMP returned unexpected quota values")
print("Local CPAMP returned all five synthetic readings")
