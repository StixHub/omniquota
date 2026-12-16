package direct

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"omniquota/internal/quota"
)

const inventory = `{"files":[
 {"provider":"codex","auth_index":"one","account_type":"oauth","email":"private@example.invalid","path":"/private/example","id_token":{"chatgpt_account_id":"workspace-1"}},
 {"provider":"claude","auth_index":"two","account_type":"oauth","unavailable":true},
 {"provider":"gemini-cli","auth_index":"three","account_type":"oauth","project_id":"synthetic-project"},
 {"provider":"antigravity","auth_index":"four","account_type":"oauth"},
 {"provider":"codex","auth_index":"five","account_type":"api_key"},
 {"provider":"claude","auth_index":"six","account_type":"oauth","disabled":true},
 {"provider":"gemini","auth_index":"seven","account_type":"oauth","status":"disabled"},
 {"provider":"claude","auth_index":"eight","account_type":"oauth"},
 {"provider":"codex","auth_index":"eight","account_type":"oauth"},
 {"provider":"claude","auth_index":"nine","account_type":"oauth","disabled":"invalid"},
 {"provider":"unsupported","auth_index":"ten","account_type":"oauth"}
]}`

func fixture(t *testing.T, files func() string, relay func(http.ResponseWriter, *http.Request, operation)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-management" || r.URL.RawQuery != "" {
			t.Error("unexpected management request")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /prefix/v8/management/credentials":
			io.WriteString(w, files())
		case "POST /prefix/v8/management/requests/api-call":
			var op operation
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if dec.Decode(&op) != nil || op.Header["Authorization"] != "Bearer $TOKEN$" {
				t.Error("invalid relay request")
				return
			}
			relay(w, r, op)
		default:
			t.Error("unexpected operation")
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/prefix/", "synthetic-management")
}

func reply(w http.ResponseWriter, body string) {
	json.NewEncoder(w).Encode(map[string]any{"status_code": 200, "body": body})
}

func TestProviders(t *testing.T) {
	c := fixture(t, func() string { return inventory }, func(w http.ResponseWriter, _ *http.Request, op operation) {
		switch op.Index {
		case "one":
			if op.Method != "GET" || op.URL != "https://chatgpt.com/backend-api/wham/usage" || op.Header["ChatGPT-Account-Id"] != "workspace-1" {
				t.Error("invalid Codex request")
			}
			reply(w, `{"plan_type":"pro","rate_limit":{"primary_window":{"used_percent":100,"limit_window_seconds":14400,"reset_at":2000000000,"reset_after_seconds":1},"secondary_window":{"used_percent":0,"limit_window_seconds":604800,"reset_after_seconds":900}},"additional_rate_limits":[{"limit_name":"GPT-5.3-Codex-Spark","rate_limit":{"primary_window":{"used_percent":43.5,"limit_window_seconds":18000}}}]}`)
		case "two":
			if op.Method != "GET" || op.URL != "https://api.anthropic.com/api/oauth/usage" || op.Header["anthropic-beta"] != "oauth-2025-04-20" {
				t.Error("invalid Claude request")
			}
			reply(w, `{"five_hour":{"utilization":0,"resets_at":"2031-01-03T02:00:00+02:00"},"seven_day":{"used_percentage":12},"seven_day_sonnet":{"utilization":null},"seven_day_opus":null,"limits":[{"kind":"weekly_scoped","percent":31,"scope":{"model":{"display_name":"Fable"}}}],"seven_day_fable":{"utilization":99}}`)
		case "three":
			if op.Method != "POST" || op.URL != "https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota" || op.Data != `{"project":"synthetic-project"}` {
				t.Error("invalid Gemini request")
			}
			reply(w, `{"buckets":[{"modelId":"gemini-2.5-pro","remainingFraction":0.125,"resetTime":"2031-01-03T00:00:00Z"},{"modelId":"gemini-2.5-flash","remainingFraction":0},{"modelId":"gemini-private@example.invalid","remainingFraction":0.9}]}`)
		case "four":
			if op.Method != "GET" || op.URL != "https://aicode.googleapis.com/v1alpha:fetchQuotaStatus" {
				t.Error("invalid Antigravity request")
			}
			reply(w, `{"buckets":[{"model":{"modelId":"claude-sonnet-4-5"},"remainingFraction":0.5}],"quotaSummary":{"groups":[{"buckets":[{"bucketId":"private","window":"5h","remainingFraction":0.625,"resetTime":"2031-01-03T00:00:00Z"},{"window":"24h","remainingAmount":"1250"},{"disabled":true,"window":"1h","remainingFraction":0}]}]}}`)
		default:
			t.Error("unexpected account")
		}
	})
	ctx := t.Context()
	accounts, err := c.Discover(ctx)
	if err != nil || len(accounts) != 4 {
		t.Fatalf("discovery: %v %v", accounts, err)
	}
	again, err := c.Discover(ctx)
	if err != nil || fmt.Sprint(again) != fmt.Sprint(accounts) {
		t.Fatal("unstable discovery")
	}
	for _, a := range accounts {
		if len(a.ID) != 64 || strings.Contains(a.ID, "private") {
			t.Fatal("unexpected selector")
		}
	}
	rows, err := c.Lookup(ctx, append(accounts, accounts[0], Account{accounts[0].ID, "codex"}))
	if err != nil || len(rows) != 12 {
		t.Fatalf("lookup: %v %v", rows, err)
	}
	byWindow := map[string]quota.Reading{}
	for _, r := range rows {
		if r.Observed.IsZero() || r.Stale || strings.Contains(fmt.Sprint(r), "private") {
			t.Fatal("invalid reading")
		}
		byWindow[fmt.Sprint(r.Provider, "/", r.Scope, "/", r.Seconds)] = r
	}
	for key, want := range map[string]float64{
		"codex/main/14400": 0, "codex/main/604800": 100, "codex/spark/18000": 56.5,
		"claude/main/18000": 100, "claude/main/604800": 88, "claude/sonnet/604800": -1, "claude/fable/604800": 69,
		"gemini/gemini-2.5-pro/0": 12.5, "gemini/gemini-2.5-flash/0": 0,
		"antigravity/claude-sonnet-4-5/0": 50, "antigravity/main/86400": -1, "antigravity/pool-" + opaqueID("bucket", "private")[:12] + "/18000": 62.5,
	} {
		r, ok := byWindow[key]
		if !ok || (want < 0) != (r.Remaining == nil) || r.Remaining != nil && *r.Remaining != want {
			t.Errorf("%s: expected %g, got %+v", key, want, r)
		}
	}
	primary, secondary := byWindow["codex/main/14400"], byWindow["codex/main/604800"]
	if primary.Plan != "pro" || primary.Reset.Unix() != 2000000000 || secondary.Reset.Sub(secondary.Observed) != 900*time.Second {
		t.Error("Codex reset or plan mismatch")
	}
	for _, key := range []string{"claude/main/18000", "gemini/gemini-2.5-pro/0"} {
		if byWindow[key].Reset.Format(time.RFC3339) != "2031-01-03T00:00:00Z" {
			t.Error("wrong UTC reset", key)
		}
	}
}

func TestIsolatedFailures(t *testing.T) {
	c := fixture(t, func() string { return inventory }, func(w http.ResponseWriter, r *http.Request, op operation) {
		switch op.Index {
		case "one":
			<-r.Context().Done()
		case "two":
			reply(w, `{"five_hour":{"utilization":10}}`)
		case "three":
			io.WriteString(w, `{"status_code":429,"body":"private"}`)
		case "four":
			reply(w, `not JSON`)
		}
	})
	c.http.Timeout = 250 * time.Millisecond
	targets, err := c.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.Lookup(t.Context(), targets)
	if err != nil || len(rows) != 1 || rows[0].Provider != "claude" {
		t.Fatalf("partial lookup: %v %v", rows, err)
	}
}

func TestAccountChanges(t *testing.T) {
	var files atomic.Value
	files.Store(inventory)
	var calls atomic.Int32
	c := fixture(t, func() string { return files.Load().(string) }, func(w http.ResponseWriter, _ *http.Request, op operation) {
		calls.Add(1)
		reply(w, `{"plan_type":"private","rate_limit":{"primary_window":{"used_percent":10,"reset_after_seconds":600}}}`)
	})
	targets, err := c.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var target Account
	for _, a := range targets {
		if a.Provider == "codex" {
			target = a
		}
	}
	profile := quota.Profile{Mode: "aliases", MaxAge: time.Minute, Accounts: []quota.Account{{ID: target.ID, Provider: target.Provider}}}
	lookup := func() []quota.Reading {
		rows, err := c.Lookup(t.Context(), []Account{target})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := lookup()
	if len(rows) != 1 || rows[0].Plan != "" {
		t.Fatal("missing quota or unexpected disclosure")
	}
	for elapsed, want := range map[time.Duration]string{0: "fresh", 2 * time.Minute: "stale", 10 * time.Minute: "unavailable"} {
		if got := quota.View(profile, rows, rows[0].Observed.Add(elapsed)).Items[0].State; got != want {
			t.Errorf("got %s, expected %s", got, want)
		}
	}
	for _, raw := range []string{`{"files":[]}`, strings.Replace(inventory, "private@", "other@", 1), strings.Replace(inventory, `"one"`, `"one","disabled":true`, 1)} {
		files.Store(raw)
		if len(lookup()) != 0 {
			t.Fatal("missing or replaced account returned data")
		}
	}
	files.Store(inventory)
	if len(lookup()) != 1 || calls.Load() != 2 {
		t.Fatal("unexpected relay count")
	}
}

func TestSafeErrors(t *testing.T) {
	for _, raw := range []string{"private", `{"files":null}`, `{"files":[],"has_more":true}`} {
		c := fixture(t, func() string { return raw }, nil)
		if _, err := c.Discover(t.Context()); err != unavailable {
			t.Fatal("expected sanitized discovery error")
		}
	}
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		http.Redirect(w, r, "/private", 302)
	}))
	defer srv.Close()
	c := New(srv.URL, "synthetic")
	if _, err := c.Lookup(t.Context(), nil); err != unavailable || count.Load() != 1 {
		t.Fatal("followed a redirect or exposed details")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Discover(ctx); err != unavailable {
		t.Fatal("cancellation ignored")
	}
}

func TestAntigravityWireFormats(t *testing.T) {
	for _, raw := range []string{
		`{"buckets":[{"model":{"modelId":"gemini-4-carbon-high"},"remainingFraction":0.75,"resetTime":"2031-01-03T00:00:00Z"}]}`,
		`{"buckets":[{"model":{"modelId":"gemini-4-carbon-high"},"remainingFraction":" 0.75 ","resetTime":"2031-01-03T00:00:00Z"}]}`,
		`{"buckets":[{"model":{"model_id":"gemini-4-carbon-high"},"remaining_fraction":"0.75","reset_time":"2031-01-03T00:00:00Z"}]}`,
	} {
		b := batch{base: quota.Reading{Provider: "antigravity"}}
		b.google([]byte(raw))
		if len(b.rows) != 1 || b.rows[0].Scope != "gemini-4-carbon-high" || b.rows[0].Remaining == nil || *b.rows[0].Remaining != 75 || b.rows[0].Reset.Year() != 2031 {
			t.Errorf("lost model reading for %s", raw)
		}
	}
	b := batch{base: quota.Reading{Provider: "antigravity"}}
	b.google([]byte(`{"quota_summary":{"groups":[{"buckets":[{"remaining_fraction":"NaN"},{"bucket_id":"internal","remaining_fraction":"0","window":"7d"}]}]}}`))
	if len(b.rows) != 1 || b.rows[0].Remaining == nil || *b.rows[0].Remaining != 0 || b.rows[0].Seconds != 604800 || !strings.HasPrefix(b.rows[0].Scope, "pool-") {
		t.Fatal("missing or malformed summary")
	}
}

func TestUnknownValues(t *testing.T) {
	b := batch{base: quota.Reading{Provider: "gemini"}}
	b.google([]byte(`[
 {"modelId":"gemini-pro","remainingFraction":1.01,"resetTime":"unknown"},
 {"modelId":"gemini-flash","remainingFraction":"invalid"},
 {"modelId":"gemini-lite","remainingFraction":null},
 {"modelId":"gemini-4-pro","remainingFraction":1},
 {"modelId":"gemini-../../private","remainingFraction":1}
 ]`))
	if len(b.rows) != 3 || b.rows[0].Remaining != nil || b.rows[1].Remaining != nil || !b.rows[0].Reset.IsZero() || *b.rows[2].Remaining != 100 {
		t.Fatal("invalid Gemini fractions or scopes")
	}
	b = batch{}
	b.codex([]byte(`{"plan_type":"private","spend_control":{"individual_limit":{"remaining_percent":0,"reset_at":2000000000}}}`))
	if len(b.rows) != 1 || b.rows[0].Seconds != 0 || b.rows[0].Scope != "monthly" || *b.rows[0].Remaining != 0 || b.rows[0].Plan != "" {
		t.Fatal("invalid spend limit")
	}
	b = batch{}
	b.codex([]byte(`{"rate_limit":{"primary_window":{"used_percent":-1},"secondary_window":{"used_percent":null,"limit_window_seconds":3600}}}`))
	if len(b.rows) != 2 || b.rows[0].Remaining != nil || b.rows[1].Remaining != nil {
		t.Fatal("unexpected Codex percentage")
	}
}

func TestMissingProjectAndInvalidWorkspace(t *testing.T) {
	c := fixture(t, func() string {
		return `{"files":[
 {"provider":"gemini-cli","auth_index":"one","account_type":"oauth"},
 {"provider":"gemini-cli","auth_index":"two","account_type":"oauth","project_id":"$TOKEN$"},
 {"provider":"codex","auth_index":"three","account_type":"oauth","id_token":{"chatgpt_account_id":"invalid\r\nheader"}}
 ]}`
	}, func(http.ResponseWriter, *http.Request, operation) { t.Error("unexpected provider call") })
	accounts, err := c.Discover(t.Context())
	if err != nil || len(accounts) != 3 {
		t.Fatal("expected three accounts")
	}
	rows, err := c.Lookup(t.Context(), accounts)
	if err != nil || len(rows) != 0 {
		t.Fatal("unexpected readings")
	}
}
