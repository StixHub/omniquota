package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"omniquota/internal/quota"
)

func TestT3MultipleProviders(t *testing.T) {
	now := time.Now().UTC()
	x, y := 0., 89.
	rows := []quota.Reading{
		{ID: "a", Provider: "codex", Scope: "main", Seconds: 18000, Remaining: &x, Observed: now, Reset: now.Add(time.Hour)},
		{ID: "b", Provider: "opencode-go", Scope: "main", Seconds: 18000, Remaining: &y, Observed: now},
		{ID: "b", Provider: "opencode-go", Scope: "main", Seconds: 604800, Remaining: &y, Observed: now, Stale: true},
		{ID: "b", Provider: "opencode-go", Scope: "monthly", Remaining: &y, Observed: now},
	}
	p := quota.Profile{MaxAge: time.Minute, Mode: "aggregate", Fields: []string{"reset_at"}, Accounts: []quota.Account{{ID: "a", Provider: "codex", Email: "private"}, {ID: "b", Provider: "opencode-go"}},
		T3: map[string]quota.T3Binding{"codex": {Label: "Example", Instance: "codex"}, "opencode-go": {Label: "Go"}}}
	key := sha256.Sum256([]byte("test"))
	h := Handler{Cache: &Cache{ready: true, rows: rows}, Clients: map[[32]byte]quota.Profile{key: p}}
	get := func(suffix, auth string, code int) string {
		r := httptest.NewRequest("GET", "/v1/quota"+suffix, nil)
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != code || strings.Contains(body, "private") {
			t.Fatal(w.Code, body)
		}
		return body
	}
	const q = "/t3"
	get("/t3/extra", "test", 404)
	if !strings.Contains(get("?format=t3", "test", 200), `"items"`) {
		t.Fatal("query changed the default response")
	}
	get(q, "bad", 401)
	var v t3Response
	raw := get(q, "test", 200)
	if json.Unmarshal([]byte(raw), &v) != nil || v.Version != 1 || len(v.Accounts) != 2 {
		t.Fatal(raw)
	}
	a, b := v.Accounts[0], v.Accounts[1]
	if a.Instance != "codex" || a.Label != "Example" || len(a.Windows) != 1 || a.Windows[0].Used != 100 || a.Windows[0].Reset == nil || b.ID != "opencode-go" || len(b.Windows) != 2 || b.Windows[0].Used != 11 || b.Windows[1].Kind != "monthly" {
		t.Fatal(raw)
	}
	delete(p.T3, "opencode-go")
	if strings.Contains(get(q, "test", 200), "opencode-go") || !strings.Contains(get("", "test", 200), "opencode-go") {
		t.Fatal("allowlist crossed formats")
	}
	rows[0].Stale = true
	get(q, "test", 503)
}

func TestT3IndividualWindows(t *testing.T) {
	remaining := 72.4
	now := time.Now().UTC()
	p := quota.Profile{MaxAge: time.Minute, Mode: "anonymous", Accounts: []quota.Account{
		{ID: "secret-a", Provider: "claude", Label: "Blue", Email: "private"},
		{ID: "secret-b", Provider: "claude", Label: "Red"},
	}}
	var rows []quota.Reading
	for _, a := range p.Accounts {
		for _, scope := range []string{"main", "opus"} {
			rows = append(rows, quota.Reading{ID: a.ID, Provider: a.Provider, Scope: scope, Seconds: 604800, Observed: now, Remaining: &remaining, Reset: now.Add(time.Hour)})
		}
	}
	v := t3View(p, quota.View(p, rows, now))
	if len(v.Accounts) != 2 || v.Accounts[0].ID == v.Accounts[1].ID {
		t.Fatal(v)
	}
	for _, a := range v.Accounts {
		if len(a.Windows) != 2 || a.Windows[0].ID == a.Windows[1].ID || a.Windows[0].Used != 27.6 || a.Windows[0].Kind != "weekly" || a.Windows[0].Reset != nil {
			t.Fatal(a)
		}
	}
	raw, err := json.Marshal(v)
	if err != nil || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secret-") {
		t.Fatal("unapproved metadata")
	}
}
