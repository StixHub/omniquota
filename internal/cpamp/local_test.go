package cpamp_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"omniquota/internal/cpamp"
	"omniquota/internal/quota"
)

// Run after examples/seed-local.py against the disposable v1.14.12 instance.
func TestLocalCPAMP(t *testing.T) {
	if os.Getenv("OMNIQUOTA_LOCAL_CPAMP") != "1" {
		t.Skip("see examples/README.md")
	}
	c := cpamp.New("http://127.0.0.1:28317", "local-synthetic-panel-only")
	var targets []cpamp.Target
	for _, id := range []string{"alpha", "beta", "hidden", "other", "old", "missing"} {
		targets = append(targets, cpamp.Target{ID: id, Provider: "codex", Account: map[string]string{
			"auth_account_id_snapshot": id, "account_snapshot": id + "@example.invalid",
		}})
	}
	lookup := func(ts []cpamp.Target) []quota.Reading {
		t.Helper()
		rows, err := c.Lookup(context.Background(), ts)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	visible, all := lookup(targets[:2]), lookup(targets)
	if len(visible) != 2 || len(all) != 5 {
		t.Fatal("run examples/seed-local.py before testing")
	}
	byID := map[string]quota.Reading{}
	for _, r := range all {
		byID[r.ID] = r
	}
	now := time.Now().UTC()
	a, b := byID["alpha"], byID["beta"]
	if a.Observed.IsZero() || !a.Observed.Equal(b.Observed) || !a.Reset.After(now) || !byID["hidden"].Reset.Before(a.Reset) || byID["hidden"].Remaining == nil || *byID["hidden"].Remaining != 0 || byID["other"].Plan != "plus" {
		t.Fatal("unexpected CPAMP readings")
	}
	alpha := quota.Account{ID: "alpha", Provider: "codex", Alias: "Blue", Label: "A", Name: "Alex", Email: "alex@example.invalid"}
	beta := quota.Account{ID: "beta", Provider: "codex", Alias: "Red", Label: "B", Name: "Robin", Email: "robin@example.invalid"}
	profile := quota.Profile{MaxAge: 15 * time.Minute, Accounts: []quota.Account{alpha, beta}}
	for _, mode := range []string{"aggregate", "anonymous", "aliases", "detailed"} {
		t.Run(mode, func(t *testing.T) {
			p := profile
			p.Mode = mode
			first := quota.Item{Provider: "codex", Scope: "main", Seconds: 604800, State: "fresh", Observed: &a.Observed, Remaining: new(80.0)}
			second := first
			second.Remaining = new(20.0)
			switch mode {
			case "aggregate":
				p.Fields = []string{"reset_at"}
				first.Method = "mean"
				first.Remaining = new(50.0)
				first.Reset = &a.Reset
			case "anonymous":
				first.Label, second.Label = "A", "B"
			case "aliases":
				first.Label, second.Label = "Blue", "Red"
			case "detailed":
				p.Fields = []string{"plan", "status", "reset_at", "name", "email"}
				first.Label, first.Name, first.Email, first.Plan, first.Status, first.Reset = "Blue", "Alex", "alex@example.invalid", "pro", "fresh", &a.Reset
				second.Label, second.Name, second.Email, second.Plan, second.Status, second.Reset = "Red", "Robin", "robin@example.invalid", "pro", "fresh", &b.Reset
			}
			want := quota.Response{Version: 1, Mode: mode, Items: []quota.Item{first}}
			if mode != "aggregate" {
				want.Items = append(want.Items, second)
			}
			for _, rows := range [][]quota.Reading{visible, all} {
				got := quota.View(p, rows, now)
				if !reflect.DeepEqual(got, want) {
					data, _ := json.Marshal(got)
					t.Errorf("unexpected view %s", data)
				}
			}
		})
	}
	for _, id := range []string{"missing", "old", "other"} {
		t.Run(id, func(t *testing.T) {
			p := profile
			p.Mode = "aliases"
			p.Accounts = []quota.Account{{ID: id, Provider: "codex", Alias: "Test"}}
			item := quota.View(p, all, now).Items[0]
			switch id {
			case "missing":
				if item.Seconds != 0 || item.State != "unavailable" || item.Remaining != nil {
					t.Fatal(item)
				}
			case "old":
				if item.State != "stale" || item.Remaining == nil || *item.Remaining != 30 || item.Observed == nil || now.Sub(*item.Observed) < time.Hour {
					t.Fatal(item)
				}
			case "other":
				if item.State != "fresh" {
					t.Fatal(item)
				}
			}
			p.Mode = "aggregate"
			p.Fields = []string{"reset_at"}
			p.Accounts = append(p.Accounts, alpha)
			item = quota.View(p, all, now).Items[0]
			if item.State != "unavailable" || item.Remaining != nil || item.Observed != nil || item.Reset != nil {
				t.Fatal(item)
			}
		})
	}
}
