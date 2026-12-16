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
