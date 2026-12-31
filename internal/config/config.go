// Package config validates the complete policy before accepting requests.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"omniquota/internal/cpamp"
	"omniquota/internal/quota"
)

type DirectTarget struct{ ID, Provider, Selector string }

type Config struct {
	SourceType               string
	DirectTargets            []DirectTarget
	ClientProfile            *quota.Profile
	Listen, Source, PanelKey string
	RefreshInterval          time.Duration
	Targets                  []cpamp.Target
	Clients                  map[[32]byte]quota.Profile
}

type account struct {
	Provider, Alias, Name, Email string
	Weight                       string
	capacity                     float64
	SelectorEnv                  string `yaml:"selector_env"`
}
type profile struct {
	T3               map[string]quota.T3Binding `yaml:"t3"`
	Mode, Method     string
	Fields, Accounts []string
	Labels           map[string]string
}
type file struct {
	Listen, Source string
	SourceType     string        `yaml:"source_type"`
	ClientProfile  string        `yaml:"cliproxyapi_client_profile"`
	PanelEnv       string        `yaml:"panel_key_env"`
	Interval       time.Duration `yaml:"refresh_interval"`
	MaxAge         time.Duration `yaml:"max_age"`
	Accounts       map[string]account
	Profiles       map[string]profile
	Clients        []struct {
		KeyEnv  string `yaml:"key_env"`
		Profile string
	}
}

var goIndex = regexp.MustCompile(`^[a-f0-9]{16}$`)
var envName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
var token = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func env(name string) string {
	if !envName.MatchString(name) {
		return ""
	}
	return os.Getenv(name)
}

// Reject YAML constructs that bypass field checks or silently coerce to strings.
func plain(n *yaml.Node, path ...string) bool {
	if len(path) == 3 && path[0] == "accounts" && path[2] == "weight" && (n.ShortTag() == "!!int" || n.ShortTag() == "!!float") && n.Anchor == "" {
		return true
	}
	if n.Anchor != "" || n.Kind == yaml.AliasNode || (n.Kind == yaml.ScalarNode && n.ShortTag() != "!!str") {
		return false
	}
	for i, child := range n.Content {
		next := path
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			next = append(path, n.Content[i-1].Value)
		}
		if !plain(child, next...) {
			return false
		}
	}
	return true
}

func Load(data []byte) (*Config, error) { return load(data, false) }

// Discovery needs only the source and its management credential.
func Discovery(data []byte) (*Config, error) { return load(data, true) }
func load(data []byte, discovery bool) (*Config, error) {
	var doc yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(data))
	if d.Decode(&doc) != nil || !plain(&doc) || d.Decode(&yaml.Node{}) != io.EOF {
		return nil, errors.New("expected one YAML document with string scalars except for account weights")
	}
	f := file{SourceType: "cpamp", Listen: "127.0.0.1:28417", Interval: time.Minute, MaxAge: 15 * time.Minute}
	d = yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if d.Decode(&f) != nil {
		return nil, errors.New("invalid or unknown YAML field")
	}
	_, port, err := net.SplitHostPort(f.Listen)
	p, e := strconv.ParseUint(port, 10, 16)
	if err != nil || e != nil || p == 0 {
		return nil, errors.New("invalid listen address")
	}
	u, err := url.Parse(f.Source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(f.Source, "#") || u.Opaque != "" || u.Hostname() != strings.TrimSpace(u.Hostname()) {
		return nil, errors.New("invalid source URL")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, errors.New("invalid source port")
		}
	}
	if f.Interval < time.Second || f.MaxAge <= 0 {
		return nil, errors.New("invalid refresh_interval or max_age")
	}
	if f.SourceType != "cpamp" && f.SourceType != "cliproxyapi" {
		return nil, errors.New("invalid source_type")
	}
	if f.SourceType == "cliproxyapi" && u.Scheme != "https" && u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil, errors.New("direct sources require HTTPS outside loopback")
	}
	c := &Config{SourceType: f.SourceType, Listen: f.Listen, Source: f.Source, PanelKey: env(f.PanelEnv), RefreshInterval: f.Interval, Clients: map[[32]byte]quota.Profile{}}
	if !token.MatchString(c.PanelKey) {
		return nil, errors.New("missing or invalid panel key")
	}
	if discovery {
		if f.SourceType != "cliproxyapi" {
			return nil, errors.New("discovery requires source_type cliproxyapi")
		}
		return c, nil
	}
	if len(f.Accounts) == 0 || len(f.Profiles) == 0 || (f.Clients == nil && f.ClientProfile == "") {
		return nil, errors.New("accounts, profiles and clients are required")
	}
	seen := map[string]bool{}
	for id, a := range f.Accounts {
		if a.Weight != "" {
			w, err := strconv.ParseFloat(a.Weight, 64)
			if err != nil || math.IsNaN(w) || w < 1e-9 || w > 1e9 {
				return nil, errors.New("invalid account weight")
			}
			a.capacity = w
			f.Accounts[id] = a
		}
		raw := env(a.SelectorEnv)
		if f.SourceType == "cliproxyapi" {
			switch a.Provider {
			case "codex", "claude", "antigravity":
			case "opencode-go":
				if !goIndex.MatchString(raw) {
					return nil, errors.New("expected OpenCode Go relay auth_index")
				}
			default:
				return nil, errors.New("invalid direct provider")
			}
			if strings.TrimSpace(id) == "" || !token.MatchString(raw) || seen[raw] || raw == c.PanelKey {
				return nil, errors.New("invalid or duplicate direct selector")
			}
			seen[raw] = true
			c.DirectTargets = append(c.DirectTargets, DirectTarget{id, a.Provider, raw})
			continue
		}
		selector := parseSelector(raw)
		if strings.TrimSpace(id) == "" || a.Provider != "codex" || selector == nil {
			return nil, errors.New("invalid account or selector")
		}
		stableID := cpamp.MemberKey(selector)
		if seen[stableID] {
			return nil, errors.New("duplicate account selector")
		}
		seen[stableID] = true
		c.Targets = append(c.Targets, cpamp.Target{ID: id, Provider: a.Provider, Account: selector})
	}
	policies := map[string]quota.Profile{}
	for id, spec := range f.Profiles {
		policy, ok := f.policy(spec)
		if strings.TrimSpace(id) == "" || !ok {
			return nil, errors.New("invalid profile, fields, labels or account list")
		}
		policies[id] = policy
	}
	if f.ClientProfile != "" {
		profile, ok := policies[f.ClientProfile]
		if f.SourceType != "cliproxyapi" || !ok || profile.Mode != "aggregate" {
			return nil, errors.New("CLIProxyAPI client authentication requires a direct aggregate profile")
		}
		c.ClientProfile = &profile
	}
	for _, client := range f.Clients {
		key := env(client.KeyEnv)
		hash := sha256.Sum256([]byte(key))
		policy, ok := policies[client.Profile]
		_, duplicate := c.Clients[hash]
		if !ok || !token.MatchString(key) || key == c.PanelKey || duplicate || seen[key] {
			return nil, errors.New("invalid client profile, missing or reused key")
		}
		c.Clients[hash] = policy
	}
	return c, nil
}

func (f file) policy(s profile) (quota.Profile, bool) {
	p := quota.Profile{Method: s.Method, Mode: s.Mode, Fields: s.Fields, MaxAge: f.MaxAge}
	if s.Mode != "aggregate" && s.Method != "" {
		return p, false
	}
	switch s.Method {
	case "", "mean", "weighted", "min", "max":
	default:
		return p, false
	}
	allowed := map[string]bool{"reset_at": true}
	switch s.Mode {
	case "aggregate", "anonymous":
	case "aliases":
		allowed["plan"] = true
	case "detailed":
		for _, field := range []string{"plan", "name", "email", "status"} {
			allowed[field] = true
		}
	default:
		return p, false
	}
	for _, field := range s.Fields {
		if !allowed[field] {
			return p, false
		}
		delete(allowed, field)
	}
	if s.Mode == "anonymous" {
		if len(s.Labels) != len(s.Accounts) {
			return p, false
		}
	} else if s.Labels != nil {
		return p, false
	}
	ids, labels := map[string]bool{}, map[string]bool{}
	for _, id := range s.Accounts {
		a, ok := f.Accounts[id]
		if !ok || ids[id] {
			return p, false
		}
		ids[id] = true
		if s.Mode != "aggregate" {
			label := a.Alias
			if s.Mode == "anonymous" {
				label = s.Labels[id]
			}
			if label == "" || strings.TrimSpace(label) != label || labels[label] {
				return p, false
			}
			labels[label] = true
		}
		if s.Method == "weighted" && a.capacity <= 0 {
			return p, false
		}
		p.Accounts = append(p.Accounts, quota.Account{Weight: a.capacity, ID: id, Provider: a.Provider, Alias: a.Alias, Label: s.Labels[id], Name: a.Name, Email: a.Email})
	}
	for provider, b := range s.T3 {
		found := false
		for _, a := range p.Accounts {
			if a.Provider == provider {
				found = true
				break
			}
		}
		if !found || b.Label == "" || strings.TrimSpace(b.Label) != b.Label || strings.TrimSpace(b.Instance) != b.Instance {
			return p, false
		}
	}
	p.T3 = s.T3
	return p, len(p.Accounts) > 0
}

// Accept only the Codex selector fields exercised by the CPAMP pilot.
// JSON unmarshalling into a map would silently overwrite duplicate keys.
func parseSelector(raw string) map[string]string {
	d := json.NewDecoder(strings.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil
	}
	result := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil || (key != "auth_account_id_snapshot" && key != "account_snapshot") {
			return nil
		}
		k := key.(string)
		var value string
		if result[k] != "" || d.Decode(&value) != nil || value == "" || strings.TrimSpace(value) != value {
			return nil
		}
		result[k] = value
	}
	if _, err := d.Token(); err != nil || d.Decode(new(any)) != io.EOF || cpamp.MemberKey(result) == "" {
		return nil
	}
	return result
}
