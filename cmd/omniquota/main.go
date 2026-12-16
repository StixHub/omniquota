package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"omniquota/internal/config"
	"omniquota/internal/cpamp"
	"omniquota/internal/httpapi"
	"omniquota/internal/quota"
)

func main() {
	path := flag.String("config", "", "path to OmniQuota YAML configuration")
	flag.Parse()
	if *path == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*path); err != nil {
		log.Fatal(err)
	}
}

func run(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cfg, err := config.Load(data)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	source := cpamp.New(cfg.Source, cfg.PanelKey)
	cache := &httpapi.Cache{}
	go cache.Run(ctx, cfg.RefreshInterval, func(ctx context.Context) ([]quota.Reading, error) {
		rows, err := source.Lookup(ctx, cfg.Targets)
		if err != nil && ctx.Err() == nil {
			log.Print("quota refresh failed")
		}
		return rows, err
	})
	server := &http.Server{Handler: httpapi.Handler{Clients: cfg.Clients, Cache: cache}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("OmniQuota listening on %s", listener.Addr())
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(deadline)
	}
}
