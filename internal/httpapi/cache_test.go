package httpapi

import (
	"testing"
	"time"

	"omniquota/internal/quota"
)

func TestRetainMissing(t *testing.T) {
	now := time.Now()
	old := []quota.Reading{
		{ID: "active", Reset: now.Add(time.Hour), Remaining: new(0.)},
		{ID: "expired", Reset: now, Remaining: new(70.)},
		{ID: "replaced", Reset: now.Add(time.Hour), Remaining: new(70.)},
	}
	next := retainMissing([]quota.Reading{{ID: "replaced", Remaining: new(50.)}}, old, now)
	if len(next) != 2 || *next[0].Remaining != 50 || next[1].ID != "active" || !next[1].Stale || old[0].Stale {
		t.Fatal(next)
	}
	if len(retainMissing(nil, next, now.Add(time.Hour))) != 0 {
		t.Fatal("expired reading retained")
	}
}

func TestRetainLastMeasurement(t *testing.T) {
	now := time.Now()
	prior := quota.Reading{ID: "blue", Observed: now.Add(-time.Minute), Reset: now.Add(time.Hour), Remaining: new(80.)}
	for _, tc := range []struct {
		name     string
		observed time.Time
		value    *float64
		want     float64
		stale    bool
	}{
		{"regression", now.Add(-2 * time.Minute), new(40.), 80, true},
		{"missing", now, nil, 80, true},
		{"recovery", now, new(0.), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := prior
			next.Observed = tc.observed
			next.Remaining = tc.value
			got := retainMissing([]quota.Reading{next}, []quota.Reading{prior}, now)
			if len(got) != 1 || got[0].Remaining == nil || *got[0].Remaining != tc.want || got[0].Stale != tc.stale {
				t.Fatal(got)
			}
		})
	}
}
