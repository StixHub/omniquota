package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"os"
	"sync/atomic"

	"omniquota/internal/config"
	"omniquota/internal/httpapi"
	"omniquota/internal/quota"
)

// The main loop is the only writer. Each generation owns its policy and cache.
type runtimeServer struct {
	lastFile   [32]byte
	unreadable bool
	active     atomic.Pointer[httpapi.Handler]
	listen     string
	authSource string
	reserved   map[[32]byte]bool
	cancel     context.CancelFunc
}

func (s *runtimeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.active.Load().ServeHTTP(w, r)
}

func (s *runtimeServer) checkFile(ctx context.Context, path string, force bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !s.unreadable || force {
			log.Print("configuration file unreadable; keeping the active policy")
		}
		s.unreadable = true
		return
	}
	s.unreadable = false
	digest := sha256.Sum256(data)
	if !force && s.lastFile == digest {
		return
	}
	s.lastFile = digest
	cfg, err := config.Load(data)
	if err != nil || s.apply(ctx, cfg, source(cfg)) != nil {
		log.Print("configuration reload rejected; keeping the active policy")
		return
	}
	log.Print("configuration reloaded")
}

func (s *runtimeServer) apply(ctx context.Context, cfg *config.Config, fetch lookup) error {
	if s.listen != "" && cfg.Listen != s.listen {
		return errors.New("listen changes require a restart")
	}
	if cfg.ClientProfile != nil && s.authSource != "" && cfg.Source != s.authSource {
		return errors.New("changing the client authentication endpoint requires a restart")
	}
	h := &httpapi.Handler{Clients: cfg.Clients, Cache: &httpapi.Cache{}}
	h.Current = func() bool { return s.active.Load() == h }
	// Previously dedicated keys must never fall through to upstream validation.
	blocked := make(map[[32]byte]bool)
	for k := range s.reserved {
		blocked[k] = true
	}
	blocked[sha256.Sum256([]byte(cfg.PanelKey))] = true
	for k := range cfg.Clients {
		blocked[k] = true
	}
	if cfg.ClientProfile != nil {
		s.authSource = cfg.Source
		h.Proxy = httpapi.NewClientAuth(cfg.Source, *cfg.ClientProfile, blocked)
	}
	s.reserved = blocked
	s.listen = cfg.Listen
	next, cancel := context.WithCancel(ctx)
	s.active.Store(h)
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = cancel
	go h.Cache.Run(next, cfg.RefreshInterval, func(ctx context.Context) ([]quota.Reading, error) {
		rows, err := fetch(ctx)
		if err != nil && ctx.Err() == nil {
			log.Print("quota refresh failed")
		}
		return rows, err
	})
	return nil
}
