// Package direct reads provider quota through CLIProxyAPI v8.
package direct

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"omniquota/internal/quota"
)

type Account struct{ ID, Provider string }

type Client struct {
	base, key string
	http      *http.Client
}

func New(baseURL, managementKey string) *Client {
	return &Client{strings.TrimRight(baseURL, "/") + "/v8/management", managementKey,
		&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var unavailable = errors.New("CLIProxyAPI quota source unavailable")

func (c *Client) request(ctx context.Context, path string, body any, dst any) error {
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return unavailable
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(data))
	if err != nil || c.key == "" || req.URL.User != nil || req.URL.RawQuery != "" || req.URL.Fragment != "" {
		return unavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return unavailable
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit || json.Unmarshal(raw, dst) != nil {
		return unavailable
	}
	return nil
}

type credential struct {
	Index                   string `json:"auth_index"`
	Provider, Status, Email string
	Disabled                bool
	Kind                    string `json:"account_type"`
	Project                 string `json:"project_id"`
	Claims                  struct {
		Workspace string `json:"chatgpt_account_id"`
	} `json:"id_token"`
}

func opaqueID(kind, value string) string {
	sum := sha256.Sum256([]byte("omniquota/v1\x00" + kind + "\x00" + value))
	return hex.EncodeToString(sum[:])
}

func (c *Client) inventory(ctx context.Context) (map[Account]credential, error) {
	var response struct {
		Files []json.RawMessage
		More  bool `json:"has_more"`
	}
	if c.request(ctx, "/credentials", nil, &response) != nil || response.Files == nil || response.More {
		return nil, unavailable
	}
	counts := map[string]int{}
	entries := make([]credential, 0, len(response.Files))
	for _, raw := range response.Files {
		var f credential
		err := json.Unmarshal(raw, &f)
		counts[f.Index]++
		if err == nil {
			entries = append(entries, f)
		}
	}
	out := map[Account]credential{}
	for _, f := range entries {
		if f.Disabled || f.Status == "disabled" || f.Kind != "oauth" || f.Index == "" || strings.TrimSpace(f.Index) != f.Index || counts[f.Index] != 1 {
			continue
		}
		switch f.Provider {
		case "codex", "claude", "antigravity":
		default:
			continue
		}
		// File-backed indices can survive account replacement at the same path.
		binding, _ := json.Marshal([]string{f.Index, strings.ToLower(f.Email), f.Claims.Workspace, f.Project})
		f.Email = ""
		out[Account{opaqueID(f.Provider, string(binding)), f.Provider}] = f
	}
	return out, nil
}

func (c *Client) Discover(ctx context.Context) ([]Account, error) {
	entries, err := c.inventory(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(entries))
	for a := range entries {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Account) int { return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}

// Lookup omits failed accounts so the snapshot store can age their previous readings.
func (c *Client) Lookup(ctx context.Context, targets []Account) ([]quota.Reading, error) {
	// Config-backed Go keys do not appear in the OAuth inventory. Only
	// the operator supplies their pinned relay indices, never an HTTP client.
	entries := make(map[Account]credential)
	needOAuth := len(targets) == 0
	for _, a := range targets {
		if a.Provider == "opencode-go" {
			entries[a] = credential{Index: a.ID}
		} else {
			needOAuth = true
		}
	}
	if needOAuth {
		oauth, err := c.inventory(ctx)
		if err != nil && len(entries) == 0 {
			return nil, err
		}
		for a, f := range oauth {
			entries[a] = f
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	results := make([][]quota.Reading, len(targets))
schedule:
	for i, a := range targets {
		f, ok := entries[a]
		if !ok {
			continue
		}
		delete(entries, a)
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			break schedule
		}
		wg.Go(func() {
			defer func() { <-slots }()
			results[i] = c.fetch(ctx, a, f)
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return slices.Concat(results...), nil
}
