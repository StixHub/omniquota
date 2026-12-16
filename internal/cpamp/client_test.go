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
		{"weekly", `{"items":[{"provider":"codex","row_key":"one","account_key":"opaque","windows":[{"duration_seconds":604800,"model_scope_key":"codex_main","remaining_percent":0,"observed_at_ms":2000}]}]}`, 1, false},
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
			rows, err := c.Lookup(context.Background(), []Target{{"one", "codex", map[string]string{"auth_account_id_snapshot": "demo"}}})
			if (err != nil) != tc.bad || len(rows) != tc.want {
				t.Fatal(err, len(rows))
			}
			if tc.want == 1 && (rows[0].Remaining == nil || *rows[0].Remaining != 0 || rows[0].Observed.Unix() != 2) {
				t.Fatal("wrong reading")
			}
		})
	}
}

func TestLookupPublicFields(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"items":[{"provider":"codex","row_key":"one","account_key":"opaque","windows":[
 {"duration_seconds":604800,"model_scope_key":"private@example.invalid","remaining_percent":20,"observed_at_ms":2000},
 {"duration_seconds":604800,"model_scope_kind":"private-file","remaining_percent":20,"observed_at_ms":2000},
 {"duration_seconds":604800,"model_scope_key":"codex_main","plan_type":"private-file","used_percent":70,"observed_at_ms":2000,"stale":true}
 ]}]}`))
	}))
	defer s.Close()
	rows, err := New(s.URL, "test").Lookup(context.Background(), []Target{{"one", "codex", map[string]string{"auth_account_id_snapshot": "demo"}}})
	if err != nil || len(rows) != 1 || rows[0].Plan != "" || rows[0].Scope != "main" || !rows[0].Stale || rows[0].Remaining == nil || *rows[0].Remaining != 30 {
		t.Fatal("unexpected normalization of source fields")
	}
}
