package quota

import (
	"testing"
	"time"
)

func TestMixedTiers(t *testing.T) {
	now := time.Now()
	p := Profile{Mode: "aggregate", MaxAge: time.Minute, Accounts: []Account{{ID: "a", Provider: "codex", Weight: 3}, {ID: "b", Provider: "codex", Weight: 1}}}
	a := Reading{ID: "a", Provider: "codex", Scope: "main", Plan: "pro", Seconds: 3600, Observed: now, Remaining: new(80.)}
	b := a
	b.ID, b.Plan, b.Remaining = "b", "plus", new(0.)
	for method, want := range map[string]float64{"weighted": 60, "min": 0, "max": 80} {
		p.Method = method
		item := View(p, []Reading{a, b}, now).Items[0]
		if item.Method != method || item.Remaining == nil || *item.Remaining != want || item.Plan != "" {
			t.Fatal(item)
		}
		for _, change := range []func(*Reading){
			func(r *Reading) { r.Scope = "spark" }, func(r *Reading) { r.Seconds++ }, func(r *Reading) { r.Stale = true }, func(r *Reading) { r.Remaining = nil }, func(r *Reading) { r.Remaining = new(101.) },
		} {
			other := b
			change(&other)
			for _, v := range View(p, []Reading{a, other}, now).Items {
				if v.Remaining != nil || v.Observed != nil || v.Reset != nil {
					t.Fatalf("%s included an incompatible measurement", method)
				}
			}
		}
	}
	p.Method = "weighted"
	p.Accounts[1].Weight = 0
	if View(p, []Reading{a, b}, now).Items[0].Remaining != nil {
		t.Fatal("missing weight")
	}
}
