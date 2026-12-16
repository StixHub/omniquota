// Package config validates the complete policy before accepting requests.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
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

type Config struct {
	Listen, Source, PanelKey string
	RefreshInterval          time.Duration
	Targets                  []cpamp.Target
	Clients                  map[[32]byte]quota.Profile
}

type account struct {
	Provider, Alias, Name, Email string
	SelectorEnv                  string `yaml:"selector_env"`
}
type profile struct {
	Mode             string
	Fields, Accounts []string
	Labels           map[string]string
}
type file struct {
	Listen, Source string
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

var envName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
var token = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func env(name string) string {
	if !envName.MatchString(name) {
		return ""
	}
	return os.Getenv(name)
}

// Reject YAML constructs that bypass field checks or silently coerce to strings.
func plain(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode || (n.Kind == yaml.ScalarNode && n.ShortTag() != "!!str") {
		return false
	}
	for _, child := range n.Content {
		if !plain(child) {
			return false
		}
	}
	return true
}

func Load(data []byte) (*Config, error) {
	var doc yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(data))
	if d.Decode(&doc) != nil || !plain(&doc) || d.Decode(&yaml.Node{}) != io.EOF {
		return nil, errors.New("expected one YAML document with string scalars")
	}
	f := file{Listen: "127.0.0.1:28417", Interval: time.Minute, MaxAge: 15 * time.Minute}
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
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("invalid source URL")
	}
	if f.Interval < time.Second || f.MaxAge <= 0 {
		return nil, errors.New("invalid refresh_interval or max_age")
	}
	c := &Config{Listen: f.Listen, Source: f.Source, PanelKey: env(f.PanelEnv), RefreshInterval: f.Interval, Clients: map[[32]byte]quota.Profile{}}
	if !token.MatchString(c.PanelKey) {
		return nil, errors.New("missing or invalid panel key")
	}
	if len(f.Accounts) == 0 || len(f.Profiles) == 0 || len(f.Clients) == 0 {
		return nil, errors.New("accounts, profiles and clients are required")
	}
	seen := map[string]bool{}
	for id, a := range f.Accounts {
		selector := parseSelector(env(a.SelectorEnv))
		if strings.TrimSpace(id) == "" || a.Provider != "codex" || selector == nil {
			return nil, errors.New("invalid account or selector")
		}
		stableID := selector["auth_account_id_snapshot"]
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
	for _, client := range f.Clients {
		key := env(client.KeyEnv)
		hash := sha256.Sum256([]byte(key))
		policy, ok := policies[client.Profile]
		_, duplicate := c.Clients[hash]
		if !ok || !token.MatchString(key) || key == c.PanelKey || duplicate {
			return nil, errors.New("invalid client profile, missing or reused key")
		}
		c.Clients[hash] = policy
	}
	return c, nil
}

func (f file) policy(s profile) (quota.Profile, bool) {
	p := quota.Profile{Mode: s.Mode, Fields: s.Fields, MaxAge: f.MaxAge}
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
		p.Accounts = append(p.Accounts, quota.Account{ID: id, Provider: a.Provider, Alias: a.Alias, Label: s.Labels[id], Name: a.Name, Email: a.Email})
	}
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
	if _, err := d.Token(); err != nil || d.Decode(new(any)) != io.EOF || result["auth_account_id_snapshot"] == "" {
		return nil
	}
	return result
}
