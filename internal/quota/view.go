package quota

import (
	"cmp"
	"math"
	"slices"
	"time"
)

type Account struct {
	ID, Provider, Alias, Label, Name, Email string
	Weight                                  float64
}
type T3Binding struct {
	Label    string
	Instance string `yaml:"provider_instance_id"`
}
type Profile struct {
	T3           map[string]T3Binding
	Mode, Method string
	Fields       []string
	Accounts     []Account
	MaxAge       time.Duration
}
type Response struct {
	Version int    `json:"version"`
	Mode    string `json:"mode"`
	Items   []Item `json:"items"`
}
type Item struct {
	Provider  string     `json:"provider"`
	Scope     string     `json:"scope"`
	Seconds   int64      `json:"window_seconds"`
	Remaining *float64   `json:"remaining_percent"`
	State     string     `json:"state"`
	Method    string     `json:"method,omitempty"`
	Observed  *time.Time `json:"observed_at,omitempty"`
	Reset     *time.Time `json:"reset_at,omitempty"`
	Label     string     `json:"label,omitempty"`
	Name      string     `json:"name,omitempty"`
	Email     string     `json:"email,omitempty"`
	Plan      string     `json:"plan,omitempty"`
	Status    string     `json:"status,omitempty"`
}
type group struct {
	provider, scope string
	seconds         int64
}

// View constructs each result solely from allowlisted accounts and public fields.
func View(p Profile, rows []Reading, now time.Time) Response {
	out := Response{1, p.Mode, []Item{}}
	if p.Mode == "aggregate" {
		out.Items = aggregate(p, rows, now)
	} else {
		for _, a := range p.Accounts {
			groups := map[group][]Reading{}
			for _, r := range rows {
				if a.ID == r.ID && a.Provider == r.Provider {
					k := group{r.Provider, r.Scope, r.Seconds}
					groups[k] = append(groups[k], r)
				}
			}
			if len(groups) == 0 {
				groups[group{a.Provider, "main", 0}] = nil
			}
			for k, rs := range groups {
				item := Item{Provider: k.provider, Scope: k.scope, Seconds: k.seconds, State: "unavailable"}
				if len(rs) == 1 {
					item.observe(rs[0], now, p.MaxAge)
				}

				switch p.Mode {
				case "anonymous":
					item.Label = a.Label
				case "aliases", "detailed":
					item.Label = a.Alias
				default:
					continue
				}
				if p.Mode == "detailed" {
					if slices.Contains(p.Fields, "email") {
						item.Email = a.Email
					}
					if slices.Contains(p.Fields, "name") {
						item.Name = a.Name
					}
				}
				if p.Mode == "detailed" && slices.Contains(p.Fields, "status") {
					item.Status = item.State
				}
				if !slices.Contains(p.Fields, "reset_at") {
					item.Reset = nil
				}
				if p.Mode == "anonymous" || !slices.Contains(p.Fields, "plan") {
					item.Plan = ""
				}
				out.Items = append(out.Items, item)
			}
		}
	}
	slices.SortFunc(out.Items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Scope, b.Scope), cmp.Compare(a.Seconds, b.Seconds))
	})
	return out
}
func (item *Item) observe(r Reading, now time.Time, age time.Duration) {
	if r.Remaining == nil || math.IsNaN(*r.Remaining) || *r.Remaining < 0 || *r.Remaining > 100 || r.Observed.IsZero() || r.Observed.After(now.Add(time.Minute)) || (!r.Reset.IsZero() && !r.Reset.After(now)) {
		return
	}
	item.Remaining = r.Remaining
	item.Observed = &r.Observed
	item.Plan = r.Plan
	if !r.Reset.IsZero() {
		item.Reset = &r.Reset
	}
	item.State = "fresh"
	if r.Stale || now.Sub(r.Observed) > age {
		item.State = "stale"
	}
}

func aggregate(p Profile, rows []Reading, now time.Time) []Item {
	method := p.Method
	if method == "" {
		method = "mean"
	}
	providers := map[string]map[string]float64{}
	for _, a := range p.Accounts {
		if providers[a.Provider] == nil {
			providers[a.Provider] = map[string]float64{}
		}
		providers[a.Provider][a.ID] = a.Weight
	}
	groups := map[group][]Reading{}
	found := map[string]bool{}
	for _, r := range rows {
		if _, ok := providers[r.Provider][r.ID]; ok {
			k := group{r.Provider, r.Scope, r.Seconds}
			groups[k] = append(groups[k], r)
			found[r.Provider] = true
		}
	}
	for provider := range providers {
		if !found[provider] {
			groups[group{provider, "main", 0}] = nil
		}
	}
	result := []Item{}
	for k, rs := range groups {
		item := Item{Provider: k.provider, Scope: k.scope, Seconds: k.seconds, Method: method, State: "unavailable"}
		seen := map[string]bool{}
		var sum, total float64
		allReset := true
		for i, r := range rs {
			v := Item{}
			v.observe(r, now, p.MaxAge)
			if seen[r.ID] || v.State != "fresh" || (method == "mean" && len(rs) > 1 && (v.Plan == "" || v.Plan != rs[0].Plan)) {
				break
			}
			value := *v.Remaining
			switch method {
			case "mean":
				sum += value
				total++
			case "weighted":
				w := providers[k.provider][r.ID]
				if !(w > 0) || math.IsInf(w, 0) {
					continue
				}
				sum += value * w
				total += w
			case "min", "max":
				if i == 0 || method == "min" && value < sum || method == "max" && value > sum {
					sum = value
				}
				total = 1
			default:
				continue
			}
			seen[r.ID] = true
			if item.Observed == nil || v.Observed.Before(*item.Observed) {
				item.Observed = v.Observed
			}
			if v.Reset == nil {
				allReset = false
			} else if item.Reset == nil || v.Reset.Before(*item.Reset) {
				item.Reset = v.Reset
			}
		}
		if len(rs) > 0 && len(rs) == len(providers[k.provider]) && len(seen) == len(rs) {
			x := math.Round(100*sum/total) / 100
			item.Remaining = &x
			item.State = "fresh"
			if !allReset || !slices.Contains(p.Fields, "reset_at") {
				item.Reset = nil
			}
		} else {
			item.Observed = nil
			item.Reset = nil
		}
		result = append(result, item)
	}
	return result
}
