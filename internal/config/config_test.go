package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("KEY", "synthetic-quota-key")
	t.Setenv("PANEL", "synthetic-panel-key")
	t.Setenv("A", `{"auth_account_id_snapshot":"a","account_snapshot":"a@b"}`)
	const good = `source: http://127.0.0.1:28317
panel_key_env: PANEL
accounts:
  x: {provider: codex, selector_env: A}
profiles:
  safe: {mode: aggregate, accounts: [x]}
clients:
  - {key_env: KEY, profile: safe}
`
	if _, err := Load([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{good + "oops: true", good + "  - {key_env: KEY, profile: safe}", strings.Replace(good, "[x]", "[x,x]", 1), strings.Replace(good, "KEY", "EMPTY", 1), strings.Replace(good, "aggregate", "aggregate, fields: [email]", 1), strings.Replace(good, "KEY", "PANEL", 1)} {
		if _, err := Load([]byte(bad)); err == nil {
			t.Fatal("accepted invalid config")
		}
	}
}
