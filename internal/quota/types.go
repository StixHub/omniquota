package quota

import "time"

// Reading is internal input. Never serialize it to a client.
type Reading struct {
	ID, Provider, Scope, Plan string
	Seconds                   int64
	Remaining                 *float64
	Observed, Reset           time.Time
	Stale                     bool
}
