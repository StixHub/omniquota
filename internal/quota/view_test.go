package quota

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestView(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	a, b, z := 80., 20., 0.
	row := func(id string, x *float64) Reading {
		return Reading{ID: id, Provider: "codex", Scope: "main", Plan: "pro", Seconds: 604800, Remaining: x, Observed: now, Reset: now.Add(time.Hour)}
	}
	p := Profile{Mode: "aggregate", MaxAge: time.Minute, Fields: []string{"reset_at"}, Accounts: []Account{{ID: "first", Provider: "codex", Alias: "Blue", Email: "private@example.invalid", Name: "Name", Label: "A"}, {ID: "second", Provider: "codex", Alias: "Red", Label: "B"}}}
	hidden := row("hidden", &z)
	hidden.Reset = now.Add(time.Second)
	rows := []Reading{row("first", &a), row("second", &b), hidden}
	dump := func() string { out, _ := json.Marshal(View(p, rows, now)); return string(out) }
	if got := dump(); got != `{"version":1,"mode":"aggregate","items":[{"provider":"codex","scope":"main","window_seconds":604800,"remaining_percent":50,"state":"fresh","method":"mean","observed_at":"1970-01-01T00:16:40Z","reset_at":"1970-01-01T01:16:40Z"}]}` {
		t.Fatal(got)
	}
	for _, mode := range []string{"anonymous", "aliases", "detailed"} {
		p.Mode = mode
		v := dump()
		if strings.Contains(v, "private") || strings.Contains(v, "hidden") || strings.Contains(v, "first") || !strings.Contains(v, map[string]string{"anonymous": "\"A\"", "aliases": "Blue", "detailed": "Blue"}[mode]) {
			t.Fatal(v)
		}
		rows[1], rows[0] = rows[0], rows[1]
		if dump() != v {
			t.Fatal("unstable")
		}
	}
	p.Fields = []string{"email", "name", "plan", "status"}
	if v := dump(); !strings.Contains(v, "private@") || !strings.Contains(v, "Name") {
		t.Fatal(v)
	}
	p.Mode = "aggregate"
	for _, bad := range [][]Reading{{row("first", &a)}, {row("first", &a), row("second", nil)}, {row("first", &a), row("second", &b), row("second", &b)}} {
		if item := View(p, bad, now).Items[0]; item.Remaining != nil {
			t.Fatal(item)
		}
	}
	x := row("first", &a)
	x.Seconds = 18000
	if len(View(p, append(rows, x), now).Items) != 2 {
		t.Fatal("windows merged")
	}
	p.Mode = "aliases"
	for _, tc := range []struct {
		after   time.Duration
		state   string
		missing bool
	}{{0, "fresh", false}, {2 * time.Minute, "stale", false}, {time.Hour, "unavailable", true}} {
		item := View(p, []Reading{row("first", &z)}, now.Add(tc.after)).Items[0]
		if item.State != tc.state || (item.Remaining == nil) != tc.missing {
			t.Fatal(item)
		}
	}
}

func TestUnknownPlanAndModeRestrictions(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	p := Profile{Mode: "aggregate", MaxAge: time.Minute, Accounts: []Account{{ID: "a", Provider: "codex", Label: "A"}, {ID: "b", Provider: "codex", Label: "B"}}}
	r := Reading{ID: "a", Provider: "codex", Scope: "main", Seconds: 604800, Observed: now, Remaining: new(60.0)}
	other := r
	other.ID = "b"
	if View(p, []Reading{r, other}, now).Items[0].Remaining != nil {
		t.Error("combined accounts without known plans")
	}
	r.Plan, other.Plan = "prolite", "prolite"
	pair := View(p, []Reading{r, other}, now).Items[0]
	if pair.Remaining == nil || *pair.Remaining != 60 || pair.Plan != "" {
		t.Error("same-tier aggregate must be available without publishing the plan")
	}
	other.Plan = "pro"
	if View(p, []Reading{r, other}, now).Items[0].Remaining != nil {
		t.Error("combined different subscription tiers")
	}
	p.Mode = "anonymous"
	p.Fields = []string{"plan", "status"}
	r.Plan = "pro"
	item := View(p, []Reading{r}, now).Items[0]
	if item.Plan != "" || item.Status != "" {
		t.Error("anonymous view exposed restricted fields")
	}
}
