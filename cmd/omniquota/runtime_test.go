package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"omniquota/internal/config"
	"omniquota/internal/direct"
	"omniquota/internal/quota"
)

func TestDiscoveryAndAllowlist(t *testing.T) {
	t.Setenv("MGMT", "synthetic-panel")
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/v8/management/requests/api-call" {
			var op struct {
				Index string `json:"auth_index"`
			}
			if json.NewDecoder(r.Body).Decode(&op) != nil || op.Index != "private-index" {
				t.Error("polled an unlisted account")
			}
			json.NewEncoder(w).Encode(map[string]any{"status_code": 200, "body": `{"five_hour":{"utilization":100}}`})
			return
		}
		if r.Method != "GET" || r.URL.Path != "/v8/management/credentials" || r.Header.Get("Authorization") != "Bearer synthetic-panel" {
			t.Error("unexpected discovery request")
		}
		fmt.Fprint(w, `{"files":[{"provider":"claude","auth_index":"private-index","account_type":"oauth","email":"private@example.invalid"}]}`)
	}))
	defer api.Close()
	var out bytes.Buffer
	base := "source_type: cliproxyapi\nsource: " + api.URL + "\npanel_key_env: MGMT\n"
	if err := discover(t.Context(), []byte(base), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "private") || strings.Contains(out.String(), "synthetic") || strings.Contains(out.String(), "profiles") {
		t.Fatal("unexpected disclosure")
	}
	fields := strings.Fields(out.String())
	if len(fields) < 4 {
		t.Fatal("missing account")
	}
	key, selector, _ := strings.Cut(fields[2], "=")
	t.Setenv(key, strings.Trim(selector, "\""))
	id := strings.TrimSuffix(fields[3], ":")
	cfg, err := config.Load([]byte(base + out.String() + "profiles:\n  safe: {mode: aggregate, accounts: [" + id + "]}\nclients: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEDICATED", "synthetic-quota")
	path := filepath.Join(t.TempDir(), "direct.yaml")
	data := base + out.String() + "profiles:\n  safe: {mode: aggregate, accounts: [" + id + "]}\nclients: [{profile: safe, key_env: DEDICATED}]\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var server runtimeServer
	server.checkFile(t.Context(), path, false)
	if server.active.Load() == nil {
		t.Fatal("valid reload rejected")
	}
	defer server.cancel()
	deadline := time.Now().Add(2 * time.Second)
	for {
		req := httptest.NewRequest("GET", "/v1/quota", nil)
		req.Header.Set("Authorization", "Bearer synthetic-quota")
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code == 200 {
			if !strings.Contains(w.Body.String(), `"remaining_percent":0`) || strings.Contains(w.Body.String(), id) {
				t.Fatal("incorrect public snapshot")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("direct snapshot unavailable")
		}
		time.Sleep(time.Millisecond)
	}
	for _, unexpected := range []bool{false, true} {
		fetch := mappedLookup(cfg.DirectTargets, func(_ context.Context, targets []direct.Account) ([]quota.Reading, error) {
			if len(targets) != 1 || targets[0].ID != os.Getenv(key) {
				t.Fatal("wrong targets")
			}
			row := quota.Reading{ID: targets[0].ID, Provider: "claude"}
			if unexpected {
				row.Provider = "codex"
			}
			return []quota.Reading{row}, nil
		})
		rows, err := fetch(t.Context())
		if unexpected && err == nil || !unexpected && (err != nil || rows[0].ID != id) {
			t.Fatal("unexpected account mapping")
		}
	}
}

func TestReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	var s runtimeServer
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := func(key string) *config.Config {
		return &config.Config{Listen: "localhost:28417", Source: "https://" + key + ".invalid", PanelKey: "management", RefreshInterval: time.Hour, Clients: map[[32]byte]quota.Profile{
			sha256.Sum256([]byte(key)): {Mode: "aliases", Accounts: []quota.Account{{ID: "local", Alias: key, Provider: "codex"}}, MaxAge: time.Minute},
		}}
	}
	request := func(key string) int {
		r := httptest.NewRequest("GET", "/v1/quota", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code == 200 && !strings.Contains(w.Body.String(), `"label":"`+key+`"`) {
			t.Error("cross-profile response")
		}
		return w.Code
	}
	ready := func(context.Context) ([]quota.Reading, error) {
		return []quota.Reading{{Provider: "codex", ID: "local", Observed: time.Now(), Remaining: new(40.)}}, nil
	}
	if err := s.apply(ctx, cfg("old"), ready); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for request("old") != 200 {
		if time.Now().After(deadline) {
			t.Fatal("not ready")
		}
		time.Sleep(time.Millisecond)
	}
	if err := os.WriteFile(path, []byte("unknown: option"), 0600); err != nil {
		t.Fatal(err)
	}
	s.checkFile(ctx, path, false)
	if request("old") != 200 {
		t.Fatal("invalid reload replaced live policy")
	}
	blocked := func(ctx context.Context) ([]quota.Reading, error) { <-ctx.Done(); return ready(ctx) }
	next := cfg("new")
	next.ClientProfile = &quota.Profile{Mode: "aggregate"}
	if err := s.apply(ctx, next, blocked); err != nil {
		t.Fatal(err)
	}
	if request("old") != 401 || request("management") != 401 || request("new") != 503 {
		t.Fatal("key or data survived reload")
	}
	changed := cfg("other")
	changed.ClientProfile = next.ClientProfile
	if s.apply(ctx, changed, ready) == nil {
		t.Fatal("changed authentication source")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				request("old")
				request("new")
			}
		})
	}
	for range 20 {
		for _, key := range []string{"new", "old"} {
			if err := s.apply(ctx, cfg(key), ready); err != nil {
				t.Fatal(err)
			}
		}
	}
	wg.Wait()
}
