"""Loopback-only CLIProxyAPI fixture for the Linux Compose installation test."""

import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Proxy(BaseHTTPRequestHandler):
    def reply(self, body, code=200):
        self.send_response(code)
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())

    def do_GET(self):
        if self.path.endswith("/v1/models"):
            ok = self.headers.get("Authorization") == "Bearer synthetic-client"
            return self.reply({"object": "list", "data": []}, 200 if ok else 401)
        if self.headers.get("Authorization") != "Bearer synthetic-management":
            return self.reply({}, 401)
        if not self.path.endswith("/v8/management/credentials"):
            return self.reply({}, 404)
        count = 2 if self.path.startswith("/many/") else 1
        self.reply({"files": [
            {"provider": "codex", "account_type": "oauth", "auth_index": str(i),
             "id_token": {"chatgpt_account_id": "workspace-" + str(i)}}
            for i in range(count)
        ]})

    def do_POST(self):
        if not self.path.endswith("/v8/management/requests/api-call"):
            return self.reply({}, 404)
        body = {"plan_type": "pro", "rate_limit": {"primary_window": {
            "used_percent": 27, "limit_window_seconds": 604800, "reset_after_seconds": 3600,
        }}}
        self.reply({"status_code": 200, "body": json.dumps(body)})


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", 38917), Proxy).serve_forever()
