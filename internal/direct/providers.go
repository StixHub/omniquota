package direct

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"omniquota/internal/quota"
)

type operation struct {
	Index  string            `json:"auth_index"`
	Method string            `json:"method"`
	URL    string            `json:"url"`
	Header map[string]string `json:"header"`
	Data   string            `json:"data,omitempty"`
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Only fixed operations may reach the management relay. Neither the target
// selector nor a provider response can supply a destination or custom headers.
func (c *Client) fetch(ctx context.Context, a Account, f credential) []quota.Reading {
	h := map[string]string{"Authorization": "Bearer $TOKEN$", "Accept": "application/json"}
	op := operation{Index: f.Index, Method: "GET", Header: h}
	switch a.Provider {
	case "codex":
		op.URL = "https://chatgpt.com/backend-api/wham/usage"
		if id := f.Claims.Workspace; id != "" {
			if !identifier.MatchString(id) {
				return nil
			}
			h["ChatGPT-Account-Id"] = id
		}
	case "claude":
		op.URL = "https://api.anthropic.com/api/oauth/usage"
		h["anthropic-beta"] = "oauth-2025-04-20"
	case "gemini":
		if !identifier.MatchString(f.Project) {
			return nil
		}
		op.Method = "POST"
		op.URL = "https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota"
		h["Content-Type"] = "application/json"
		body, _ := json.Marshal(map[string]string{"project": f.Project})
		op.Data = string(body)
	case "antigravity":
		op.URL = "https://aicode.googleapis.com/v1alpha:fetchQuotaStatus"
	default:
		return nil
	}
	var reply struct {
		Status int `json:"status_code"`
		Body   string
	}
	observed := time.Now().UTC()
	if c.request(ctx, "/requests/api-call", op, &reply) != nil || reply.Status != 200 {
		return nil
	}
	b := batch{base: quota.Reading{ID: a.ID, Provider: a.Provider, Observed: observed}}
	raw := []byte(reply.Body)
	switch a.Provider {
	case "codex":
		b.codex(raw)
	case "claude":
		b.claude(raw)
	default:
		b.google(raw)
	}
	return b.rows
}

type batch struct {
	base quota.Reading
	rows []quota.Reading
}

func (b *batch) add(scope string, seconds int64, remaining *float64, reset time.Time) {
	r := b.base
	r.Scope = scope
	if seconds > 0 && seconds <= 1<<53-1 {
		r.Seconds = seconds
	}
	if remaining != nil && *remaining >= 0 && *remaining <= 100 {
		r.Remaining = remaining
	}
	if utc := reset.UTC(); utc.Year() > 0 && utc.Year() <= 9999 {
		r.Reset = utc
	}
	b.rows = append(b.rows, r)
}

func inverse(used *float64) *float64 {
	if used == nil || *used < 0 || *used > 100 {
		return nil
	}
	x := 100 - *used
	return &x
}

type codexWindow struct {
	Used    *float64 `json:"used_percent"`
	Seconds int64    `json:"limit_window_seconds"`
	Reset   int64    `json:"reset_at"`
	After   *int64   `json:"reset_after_seconds"`
}
type codexLimit struct {
	Primary   *codexWindow `json:"primary_window"`
	Secondary *codexWindow `json:"secondary_window"`
}

func (b *batch) codex(raw []byte) {
	var data struct {
		Plan   string     `json:"plan_type"`
		Main   codexLimit `json:"rate_limit"`
		Review codexLimit `json:"code_review_rate_limit"`
		Extra  []struct {
			Name    string     `json:"limit_name"`
			Feature string     `json:"metered_feature"`
			Limit   codexLimit `json:"rate_limit"`
		} `json:"additional_rate_limits"`
		Spend struct {
			Individual struct {
				Remaining *float64 `json:"remaining_percent"`
				Reset     int64    `json:"reset_at"`
			} `json:"individual_limit"`
		} `json:"spend_control"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return
	}
	switch data.Plan {
	case "free", "go", "plus", "pro", "prolite", "team", "business", "enterprise", "edu":
		b.base.Plan = data.Plan
	}
	add := func(scope string, limit codexLimit) {
		for _, w := range []*codexWindow{limit.Primary, limit.Secondary} {
			if w == nil {
				continue
			}
			var end time.Time
			if w.Reset > 0 && w.Reset <= 253402300799 {
				end = time.Unix(w.Reset, 0)
			} else if w.After != nil && *w.After >= 0 && *w.After <= 31536000 {
				end = b.base.Observed.Add(time.Duration(*w.After) * time.Second)
			}
			b.add(scope, w.Seconds, inverse(w.Used), end)
		}
	}
	add("main", data.Main)
	add("code-review", data.Review)
	for _, x := range data.Extra {
		switch strings.ToLower(x.Name) {
		case "gpt-5.3-codex-spark", "codex spark", "spark":
			add("spark", x.Limit)
		default:
			if x.Feature == "codex_bengalfox" || x.Feature == "codex_spark" {
				add("spark", x.Limit)
			}
		}
	}
	if s := data.Spend.Individual; data.Main.Primary == nil && data.Main.Secondary == nil && s.Remaining != nil {
		var end time.Time
		if s.Reset > 0 && s.Reset <= 253402300799 {
			end = time.Unix(s.Reset, 0)
		}
		b.add("monthly", 0, s.Remaining, end)
	}
}

func (b *batch) claude(raw []byte) {
	var data map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil {
		return
	}
	var limits []struct {
		Kind    string
		Percent *float64
		Reset   string `json:"resets_at"`
		Scope   struct {
			Model struct {
				Name string `json:"display_name"`
			}
		}
	}
	_ = json.Unmarshal(data["limits"], &limits)
	fable := false
	for _, l := range limits {
		if l.Kind == "weekly_scoped" && strings.EqualFold(l.Scope.Model.Name, "fable") && l.Percent != nil {
			reset, _ := time.Parse(time.RFC3339, l.Reset)
			b.add("fable", 604800, inverse(l.Percent), reset)
			fable = true
			break
		}
	}
	for _, spec := range []struct {
		key, scope string
		seconds    int64
	}{
		{"five_hour", "main", 18000}, {"seven_day", "main", 604800},
		{"seven_day_opus", "opus", 604800}, {"seven_day_sonnet", "sonnet", 604800},
		{"seven_day_oauth_apps", "oauth-apps", 604800}, {"seven_day_cowork", "cowork", 604800},
		{"seven_day_fable", "fable", 604800}, {"fable_weekly", "fable", 604800}, {"fable_seven_day", "fable", 604800},
	} {
		var w *struct {
			Utilization *float64
			Used        *float64 `json:"used_percentage"`
			Reset       string   `json:"resets_at"`
		}
		if json.Unmarshal(data[spec.key], &w) != nil || w == nil {
			continue
		}
		if spec.scope == "fable" && fable {
			continue
		}
		if w.Utilization == nil {
			w.Utilization = w.Used
		}
		if spec.scope == "fable" && w.Utilization != nil {
			fable = true
		}
		reset, _ := time.Parse(time.RFC3339, w.Reset)
		b.add(spec.scope, spec.seconds, inverse(w.Utilization), reset)
	}
}

type fractionValue float64

// AI Code returns both JSON numbers and strings for the same measurement.
func (v *fractionValue) UnmarshalJSON(raw []byte) error {
	text := string(raw)
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
		return unavailable
	}
	*v = fractionValue(x)
	return nil
}

type modelRef struct {
	ID    string `json:"modelId"`
	AltID string `json:"model_id"`
}

func (m modelRef) name() string {
	if m.ID != "" {
		return m.ID
	}
	return m.AltID
}

type bucket struct {
	modelRef
	Model                       modelRef
	BucketID, Window, ResetTime string
	Disabled                    bool
	RemainingFraction           *fractionValue
	AltFraction                 *fractionValue `json:"remaining_fraction"`
	AltReset                    string         `json:"reset_time"`
	AltBucketID                 string         `json:"bucket_id"`
}

// A malformed bucket must not discard other model windows.
type buckets []bucket

func (bs *buckets) UnmarshalJSON(raw []byte) error {
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		var w *bucket
		if json.Unmarshal(entry, &w) == nil && w != nil {
			if w.RemainingFraction == nil {
				w.RemainingFraction = w.AltFraction
			}
			if w.ResetTime == "" {
				w.ResetTime = w.AltReset
			}
			if w.BucketID == "" {
				w.BucketID = w.AltBucketID
			}
			*bs = append(*bs, *w)
		}
	}
	return nil
}

type group struct{ Buckets buckets }

var modelName = regexp.MustCompile(`^(gemini|claude|gpt|gemma|imagen|google|antigravity|tab|model)[-_.][a-z0-9]+([._-][a-z0-9]+)*$`)

func (b *batch) google(raw []byte) {
	var data struct {
		Buckets      buckets
		Groups       []group
		QuotaSummary struct{ Groups []group }
		AltSummary   struct{ Groups []group } `json:"quota_summary"`
	}
	if json.Unmarshal(raw, &data) != nil {
		if b.base.Provider != "gemini" || json.Unmarshal(raw, &data.Buckets) != nil {
			return
		}
	}
	for _, w := range data.Buckets {
		scope := strings.ToLower(strings.TrimSpace(w.name()))
		if b.base.Provider == "antigravity" {
			scope = strings.ToLower(strings.TrimSpace(w.Model.name()))
		}
		if len(scope) <= 80 && modelName.MatchString(scope) {
			b.fraction(scope, w)
		}
	}
	if b.base.Provider != "antigravity" {
		return
	}
	groups := data.QuotaSummary.Groups
	if len(groups) == 0 {
		groups = data.AltSummary.Groups
	}
	if len(groups) == 0 {
		groups = data.Groups
	}
	for _, g := range groups {
		for _, w := range g.Buckets {
			// Keep free-form bucket labels and descriptions private.
			scope := "main"
			if w.BucketID != "" {
				scope = "pool-" + opaqueID("bucket", w.BucketID)[:12]
			}
			b.fraction(scope, w)
		}
	}
}

func (b *batch) fraction(scope string, w bucket) {
	if w.Disabled {
		return
	}
	var remaining *float64
	if w.RemainingFraction != nil {
		x := float64(*w.RemainingFraction) * 100
		remaining = &x
	}
	reset, _ := time.Parse(time.RFC3339, w.ResetTime)
	d, _ := time.ParseDuration(w.Window)
	if d%time.Second != 0 {
		d = 0
	}
	if w.Window == "7d" {
		d = 7 * 24 * time.Hour
	}
	b.add(scope, int64(d/time.Second), remaining, reset)
}
