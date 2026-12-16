package cpamp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookup(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        int
		bad         bool
	}{
		{"weekly", `{"items":[{"provider":"codex","row_key":"one","account_key":"usage-account-history:3:codex-member:636F646578:64656D6F:614062","windows":[{"duration_seconds":604800,"model_scope_key":"codex_main","remaining_percent":0,"plan_type":"prolite","observed_at_ms":2000}]}]}`, 1, false},
		{"empty", `{"items":[{"row_key":"one","account_key":"a","provider":"codex","windows":[]}]}`, 0, false},
		{"duplicate", `{"items":[{"row_key":"one","account_key":"a","provider":"codex"},{"row_key":"one","account_key":"b","provider":"codex"}]}`, 0, true},
		{"other", `{"items":[{"row_key":"two","account_key":"a","provider":"codex"}]}`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct{ Accounts []Target }
				if r.Method != "POST" || r.URL.Path != "/v0/management/quota-snapshots/query" || r.Header.Get("Authorization") != "Bearer test" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Accounts) != 1 || body.Accounts[0].Account["auth_account_id_snapshot"] != "demo" {
					t.Error("wrong request")
				}
				w.Write([]byte(tc.reply))
			}))
			defer s.Close()
			c := New(s.URL, "test")
			rows, err := c.Lookup(context.Background(), []Target{{"one", "codex", map[string]string{"auth_account_id_snapshot": "demo", "account_snapshot": "a@b"}}})
			if (err != nil) != tc.bad || len(rows) != tc.want {
				t.Fatal(err, len(rows))
			}
			if tc.want == 1 && (rows[0].Remaining == nil || *rows[0].Remaining != 0 || rows[0].Observed.Unix() != 2 || rows[0].Plan != "prolite") {
				t.Fatal("wrong reading")
			}
		})
	}
}

func TestLookupPublicFields(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"items":[{"provider":"codex","row_key":"one","account_key":"usage-account-history:3:codex-member:636F646578:64656D6F:614062","windows":[
 {"duration_seconds":604800,"model_scope_key":"private@example.invalid","remaining_percent":20,"observed_at_ms":2000},
 {"duration_seconds":604800,"model_scope_kind":"private-file","remaining_percent":20,"observed_at_ms":2000},
 {"duration_seconds":604800,"model_scope_key":"codex_main","plan_type":"private-file","used_percent":70,"observed_at_ms":2000,"stale":true}
 ]}]}`))
	}))
	defer s.Close()
	rows, err := New(s.URL, "test").Lookup(context.Background(), []Target{{"one", "codex", map[string]string{"auth_account_id_snapshot": "demo", "account_snapshot": "a@b"}}})
	if err != nil || len(rows) != 1 || rows[0].Plan != "" || rows[0].Scope != "main" || !rows[0].Stale || rows[0].Remaining == nil || *rows[0].Remaining != 30 {
		t.Fatal("unexpected normalization of source fields")
	}
}

func TestBindBeforePublishing(t *testing.T) {
	targets := []Target{{"one", "codex", map[string]string{"auth_account_id_snapshot": "a", "account_snapshot": "X@Y"}}, {"two", "codex", map[string]string{"auth_account_id_snapshot": "b", "account_snapshot": "y@z"}}}
	const prefix = "usage-account-history:3:codex-member:636F646578:"
	for _, tc := range []struct {
		name, k1, k2 string
		second       any
		want         int
	}{
		{"valid", "61:784079", "62:79407A", 20, 2},
		{"swapped", "62:79407A", "61:784079", 20, 0},
		{"bad-hidden", "61:784079", "62:79407A", 101, 1},
		{"invalid-type-hidden", "61:784079", "62:79407A", "not a number", 1},
		{"wrong-member", "61:784079", "62:784079", 20, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				row := func(id, key string, left any) any {
					return map[string]any{"row_key": id, "provider": "codex", "account_key": prefix + key, "windows": []any{map[string]any{"duration_seconds": 604800, "observed_at_ms": 2000, "model_scope_key": "codex_main", "remaining_percent": left}}}
				}
				json.NewEncoder(w).Encode(map[string]any{"items": []any{row("one", tc.k1, 80), row("two", tc.k2, tc.second)}})
			}))
			defer server.Close()
			rows, err := New(server.URL, "test").Lookup(t.Context(), targets)
			if err != nil || len(rows) != tc.want || (len(rows) > 0 && rows[0].ID != "one") {
				t.Fatal(rows, err)
			}
		})
	}
}
