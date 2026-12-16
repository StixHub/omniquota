package config

import (
	"strings"
	"testing"
	"time"
)

func TestPolicy(t *testing.T) {
	t.Setenv("PANEL", "panel")
	t.Setenv("KEY", "quota")
	t.Setenv("OTHER", "quota")
	t.Setenv("SELECTOR", `{"auth_account_id_snapshot":"alpha","account_snapshot":"a@b"}`)
	const base = `source: http://localhost:28317
panel_key_env: PANEL
refresh_interval: 5s
max_age: 3m
accounts:
  x: {provider: codex, selector_env: SELECTOR, alias: Blue, email: demo@example.invalid}
profiles:
  safe: {mode: anonymous, accounts: [x], labels: {x: A}}
clients:
  - {key_env: KEY, profile: safe}
`
	c, err := Load([]byte(base))
	if err != nil || c.Listen != "127.0.0.1:28417" || c.RefreshInterval != 5*time.Second {
		t.Fatal(err)
	}
	for _, p := range c.Clients {
		if p.MaxAge != 3*time.Minute || p.Accounts[0].Label != "A" {
			t.Fatal("bad profile")
		}
	}
	for _, change := range [][2]string{
		{"5s", "0s"}, {"3m", "-1m"}, {"anonymous", "unknown"}, {"anonymous", "aliases"},
		{"labels: {x: A}", "labels: {x: ''}"}, {"x: A", "y: A"}, {"x: A", "x: A, y: B"},
		{"labels: {x: A}", "fields: [email]"}, {"anonymous", "anonymous, fields: [plan]"},
		{"anonymous", "anonymous, fields: [reset_at,reset_at]"}, {"[x]", "[missing]"},
		{"profile: safe", "profile: missing"}, {"alias: Blue", "extra: Blue"}, {"alias: Blue", "alias: null"},
		{"alias: Blue", "alias: 123"}, {"SELECTOR", "MISSING"}, {"localhost", "user@localhost"},
		{"http:", "file:"}, {"KEY, profile: safe}", "KEY, profile: safe}\n  - {key_env: OTHER, profile: safe}"},
	} {
		if _, err := Load([]byte(strings.Replace(base, change[0], change[1], 1))); err == nil {
			t.Errorf("accepted %q", change)
		}
	}
	for _, suffix := range []string{"---\n{}", "panel_key_env: PANEL", "listen: localhost:0", "listen: localhost"} {
		if _, err := Load([]byte(base + suffix)); err == nil {
			t.Errorf("accepted %s", suffix)
		}
	}
}
