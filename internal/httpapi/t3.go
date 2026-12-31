package httpapi

import (
	"encoding/base64"
	"math"
	"strconv"
	"time"

	"omniquota/internal/quota"
)

type t3Response struct {
	Version  int         `json:"version"`
	Accounts []t3Account `json:"accounts"`
}
type t3Account struct {
	ID       string     `json:"id"`
	Label    string     `json:"label"`
	Instance string     `json:"providerInstanceId,omitempty"`
	Windows  []t3Window `json:"windows"`
}
type t3Window struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Label string     `json:"label"`
	Used  float64    `json:"usedPercent"`
	Reset *time.Time `json:"resetsAt,omitempty"`
}

// Only consume the authorized view. T3 has no representation for stale
// percentages, and a missing value must never look like an exhausted quota.
func t3View(p quota.Profile, v quota.Response) t3Response {
	out := t3Response{Version: 1}
	indices := map[string]int{}
	for _, item := range v.Items {
		if item.State != "fresh" || item.Remaining == nil {
			continue
		}
		binding, ok := p.T3[item.Provider]
		if p.T3 != nil && !ok {
			continue
		}
		id, label := item.Provider, binding.Label
		if label == "" {
			label = item.Provider
		}
		if item.Label != "" {
			id += "." + base64.RawURLEncoding.EncodeToString([]byte(item.Label))
			label += " · " + item.Label
		}
		i, ok := indices[id]
		if !ok {
			i = len(out.Accounts)
			indices[id] = i
			out.Accounts = append(out.Accounts, t3Account{ID: id, Label: label, Instance: binding.Instance})
		}
		a := &out.Accounts[i]
		a.Windows = append(a.Windows, windowForT3(item))
	}
	return out
}

func windowForT3(item quota.Item) t3Window {
	seconds := strconv.FormatInt(item.Seconds, 10)
	w := t3Window{ID: item.Scope + "-" + seconds, Kind: "other", Used: math.Round((100-*item.Remaining)*1e9) / 1e9, Reset: item.Reset}
	switch {
	case item.Scope == "monthly":
		w.Kind, w.Label = "monthly", "Monthly"
		return w
	case item.Seconds == 18000:
		w.Kind, w.Label = "session", "5h"
	case item.Seconds == 604800:
		w.Kind, w.Label = "weekly", "Weekly"
	case item.Seconds > 0:
		w.Label = seconds + "s"
		if item.Seconds%86400 == 0 {
			w.Label = strconv.FormatInt(item.Seconds/86400, 10) + "d"
		} else if item.Seconds%3600 == 0 {
			w.Label = strconv.FormatInt(item.Seconds/3600, 10) + "h"
		}
	}
	if item.Scope != "main" {
		if w.Label != "" {
			w.Label = " · " + w.Label
		}
		w.Label = item.Scope + w.Label
	}
	if w.Label == "" {
		w.Label = "Quota"
	}
	return w
}
