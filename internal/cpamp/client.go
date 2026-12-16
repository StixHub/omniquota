// Package cpamp reads quota observations without requesting a provider refresh.
package cpamp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"omniquota/internal/quota"
)

type Target struct {
	ID       string            `json:"row_key"`
	Provider string            `json:"provider"`
	Account  map[string]string `json:"account"`
}
type Client struct {
	url, key string
	http     *http.Client
}

func New(base, key string) *Client {
	return &Client{strings.TrimRight(base, "/") + "/v0/management/quota-snapshots/query", key,
		&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type window struct {
	Seconds      int64    `json:"duration_seconds"`
	Scope        string   `json:"model_scope_key"`
	Kind         string   `json:"model_scope_kind"`
	Plan         string   `json:"plan_type"`
	Remaining    *float64 `json:"remaining_percent"`
	Used         *float64 `json:"used_percent"`
	Observed     int64    `json:"observed_at_ms"`
	End          int64    `json:"cycle_end_ms"`
	Stale        bool
	Availability string
}
type item struct {
	ID       string `json:"row_key"`
	Key      string `json:"account_key"`
	Provider string
	Windows  []json.RawMessage
}

var invalid = errors.New("invalid or ambiguous quota response")

// MemberKey matches CPAMP v1.14.12 usageidentity.AccountKey (format v3).
// A workspace alone does not distinguish members. The encoded key is
// reversible, so it must never leave this adapter in a log or response.
func MemberKey(account map[string]string) string {
	workspace, member := account["auth_account_id_snapshot"], account["account_snapshot"]
	local, domain, ok := strings.Cut(member, "@")
	if workspace == "" || strings.TrimSpace(workspace) != workspace || !ok || local == "" || domain == "" || strings.Contains(domain, "@") {
		return ""
	}
	for _, r := range member {
		if r < 33 || r > 126 {
			return ""
		}
	}
	return fmt.Sprintf("usage-account-history:3:codex-member:%X:%X:%X", "codex", workspace, strings.ToLower(member))
}

func (c *Client) Lookup(ctx context.Context, targets []Target) ([]quota.Reading, error) {
	data, err := json.Marshal(map[string]any{"accounts": targets})
	if err != nil {
		return nil, invalid
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.url, bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	r, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("quota source unreachable")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("quota source HTTP %d", r.StatusCode)
	}
	var reply struct{ Items []item }
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil || len(raw) >= 4<<20 || json.Unmarshal(raw, &reply) != nil || len(reply.Items) != len(targets) {
		return nil, invalid
	}
	expected := map[string]Target{}
	seen := map[string]bool{}
	for _, v := range targets {
		k := MemberKey(v.Account)
		if k == "" || seen[k] || v.Provider != "codex" {
			return nil, invalid
		}
		seen[k] = true
		expected[v.ID] = v
	}
	var rows []quota.Reading
	for _, i := range reply.Items {
		target, known := expected[i.ID]
		if !known {
			return nil, invalid
		}
		delete(expected, i.ID)
		if i.Provider != target.Provider || i.Key != MemberKey(target.Account) {
			continue
		}
		for _, rawWindow := range i.Windows {
			var w window
			if json.Unmarshal(rawWindow, &w) != nil {
				continue
			}
			if w.Seconds <= 0 || w.Observed <= 0 || w.Availability == "inactive" {
				continue
			}
			if w.Remaining == nil && w.Used != nil {
				x := 100 - *w.Used
				w.Remaining = &x
			}
			if w.Remaining != nil && (*w.Remaining < 0 || *w.Remaining > 100) {
				continue
			}
			// CPAMP scope and plan strings are free-form. Only expose known
			// values, and never merge an unrecognized scope into the main quota.
			if w.Kind != "" && w.Kind != "family" {
				continue
			}
			var scope string
			switch w.Scope {
			case "codex_main":
				scope = "main"
			case "codex_spark":
				scope = "spark"
			default:
				continue
			}
			switch w.Plan {
			case "free", "go", "plus", "pro", "prolite", "team", "business", "enterprise", "edu":
			default:
				w.Plan = ""
			}
			row := quota.Reading{ID: i.ID, Provider: i.Provider, Plan: w.Plan, Scope: scope, Seconds: w.Seconds, Remaining: w.Remaining, Observed: time.UnixMilli(w.Observed).UTC(), Stale: w.Stale}
			if w.End > 0 {
				row.Reset = time.UnixMilli(w.End).UTC()
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}
