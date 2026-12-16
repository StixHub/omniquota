package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"omniquota/internal/config"
	"omniquota/internal/cpamp"
	"omniquota/internal/direct"
	"omniquota/internal/quota"
)

func discover(ctx context.Context, data []byte, out io.Writer) error {
	cfg, err := config.Discovery(data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	accounts, err := direct.New(cfg.Source, cfg.PanelKey).Discover(ctx)
	if err != nil {
		return errors.New("account discovery failed")
	}
	return writeAccounts(out, accounts)
}

// Stable names keep a changed discovery order from reassigning an existing label.
func writeAccounts(out io.Writer, accounts []direct.Account) error {
	if len(accounts) == 0 {
		return errors.New("no supported accounts found")
	}
	var b strings.Builder
	b.WriteString("accounts:\n")
	for _, a := range accounts {
		sum := sha256.Sum256([]byte(a.Provider + "\x00" + a.ID))
		name := fmt.Sprintf("%s_%x", a.Provider, sum[:6])
		variable := "OMNIQUOTA_" + strings.ToUpper(name)
		fmt.Fprintf(&b, "  # %s=%q\n  %s: {provider: %s, selector_env: %s}\n", variable, a.ID, name, a.Provider, variable)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

type lookup func(context.Context) ([]quota.Reading, error)

func source(cfg *config.Config) lookup {
	if cfg.SourceType == "cpamp" {
		client := cpamp.New(cfg.Source, cfg.PanelKey)
		return func(ctx context.Context) ([]quota.Reading, error) { return client.Lookup(ctx, cfg.Targets) }
	}
	client := direct.New(cfg.Source, cfg.PanelKey)
	return mappedLookup(cfg.DirectTargets, client.Lookup)
}

func mappedLookup(allowed []config.DirectTarget, fetch func(context.Context, []direct.Account) ([]quota.Reading, error)) lookup {
	ids := map[direct.Account]string{}
	targets := make([]direct.Account, 0, len(allowed))
	for _, a := range allowed {
		target := direct.Account{ID: a.Selector, Provider: a.Provider}
		ids[target] = a.ID
		targets = append(targets, target)
	}
	return func(ctx context.Context) ([]quota.Reading, error) {
		rows, err := fetch(ctx, targets)
		if err != nil {
			return nil, err
		}
		for i, r := range rows {
			id, ok := ids[direct.Account{ID: r.ID, Provider: r.Provider}]
			if !ok {
				return nil, errors.New("unexpected account in direct response")
			}
			rows[i].ID = id
		}
		return rows, nil
	}
}
