// Command quickstart serves synthetic observations through the real v1 API.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"omniquota/internal/config"
	"omniquota/internal/httpapi"
	"omniquota/internal/quota"
)

// The demo container overrides this at build time. Compose binds the
// published port to the host's loopback interface in either case.
var address = "127.0.0.1:28417"

func main() {
	handler, err := demo(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Synthetic OmniQuota demo • http://127.0.0.1:28417\nQuota key: demo-only-aggregate-key (50% weekly remaining)\nPress Ctrl+C to stop.")
	server := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.Serve(listener))
}

func demo(ctx context.Context) (http.Handler, error) {
	data, err := os.ReadFile("examples/demo.yaml")
	if err != nil {
		return nil, err
	}
	// Override inherited values in this process only. Never dial the configured source.
	for _, id := range []string{"alpha", "beta"} {
		selector := fmt.Sprintf(`{"auth_account_id_snapshot":"%s","account_snapshot":"%s@example.invalid"}`, id, id)
		if err := os.Setenv("DEMO_"+strings.ToUpper(id), selector); err != nil {
			return nil, err
		}
	}
	if err := os.Setenv("DEMO_PANEL", "local-synthetic-panel-only"); err != nil {
		return nil, err
	}
	for _, mode := range []string{"aggregate", "anonymous", "aliases", "detailed"} {
		if err := os.Setenv("DEMO_"+strings.ToUpper(mode), "demo-only-"+mode+"-key"); err != nil {
			return nil, err
		}
	}
	cfg, err := config.Load(data)
	if err != nil {
		return nil, err
	}
	cache := &httpapi.Cache{}
	go cache.Run(ctx, cfg.RefreshInterval, func(context.Context) ([]quota.Reading, error) {
		now := time.Now().UTC()
		weekly := func(id string, left float64) quota.Reading {
			return quota.Reading{ID: id, Provider: "codex", Scope: "main", Plan: "plus", Seconds: 604800, Remaining: &left, Observed: now, Reset: now.Truncate(7 * 24 * time.Hour).Add(7 * 24 * time.Hour)}
		}
		return []quota.Reading{weekly("alpha", 80), weekly("beta", 20)}, nil
	})
	return httpapi.Handler{Clients: cfg.Clients, Cache: cache}, nil
}
