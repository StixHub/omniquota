package config

import (
	"strings"
	"testing"
)

func TestDirectPolicy(t *testing.T) {
	t.Setenv("MGMT", "management")
	t.Setenv("CLIENT", "quota")
	t.Setenv("ONE", "opaque1")
	t.Setenv("TWO", "opaque2")
	const source = `source_type: cliproxyapi
source: https://proxy.example.invalid
panel_key_env: MGMT
`
	const good = source + `accounts:
  first: {provider: claude, selector_env: ONE, weight: 1.5}
  second: {provider: claude, selector_env: TWO, weight: 3}
profiles:
  safe: {mode: aggregate, method: weighted, accounts: [first, second]}
clients: [{profile: safe, key_env: CLIENT}]
cliproxyapi_client_profile: safe
`
	if _, err := Discovery([]byte(source)); err != nil {
		t.Fatal(err)
	}
	if _, err := Load([]byte(source)); err == nil {
		t.Fatal("served discovery configuration")
	}
	c, err := Load([]byte(good))
	if err != nil || c.ClientProfile == nil || c.ClientProfile.Accounts[0].Weight != 1.5 || len(c.DirectTargets) != 2 {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"https", "http"}, {"TWO", "ONE"}, {"1.5", "0"}, {"1.5", ".nan"}, {", weight: 3", ""}, {"weighted", "sum"}, {"aggregate, method: weighted", "anonymous, labels: {first: A, second: B}"}, {"client_profile: safe", "client_profile: invalid"}, {"claude", "other"}, {"cliproxyapi\n", "cpamp\n"}} {
		if _, err := Load([]byte(strings.Replace(good, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted %v", pair)
		}
	}
}

func TestGoT3(t *testing.T) {
	t.Setenv("MGMT", "management")
	t.Setenv("GO_INDEX", "0123456789abcdef")
	const data = `source_type: cliproxyapi
source: http://127.0.0.1:8317
panel_key_env: MGMT
accounts:
  go: {provider: opencode-go, selector_env: GO_INDEX}
profiles:
  shared:
    mode: aggregate
    accounts: [go]
    t3:
      opencode-go: {label: "Example · Go", provider_instance_id: opencode}
cliproxyapi_client_profile: shared
`
	c, err := Load([]byte(data))
	if err != nil || c.ClientProfile.T3["opencode-go"].Instance != "opencode" {
		t.Fatal(err)
	}
	for _, bad := range []string{"codex: {label: Demo}", "opencode-go: {label: ' '}"} {
		if _, err := Load([]byte(strings.Replace(data, `opencode-go: {label: "Example · Go", provider_instance_id: opencode}`, bad, 1))); err == nil {
			t.Error("accepted invalid mapping")
		}
	}
	t.Setenv("GO_INDEX", "not-a-relay-index")
	if _, err := Load([]byte(data)); err == nil {
		t.Error("invalid selector accepted")
	}
}
