package main

import (
	"context"
	"crypto/sha256"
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
)

func main() {
	path := flag.String("config", "", "path to OmniQuota YAML configuration")
	discovery := flag.Bool("discover", false, "print candidate CLIProxyAPI accounts and exit")
	flag.Parse()
	if *path == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*path, *discovery); err != nil {
		log.Fatal(err)
	}
}

func run(path string, discovery bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if discovery {
		return discover(context.Background(), data, os.Stdout)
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
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)
	changes := time.NewTicker(5 * time.Second)
	defer changes.Stop()
	runtime := runtimeServer{lastFile: sha256.Sum256(data)}
	if err := runtime.apply(ctx, cfg, source(cfg)); err != nil {
		return err
	}
	server := &http.Server{Handler: &runtime, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("OmniQuota listening on %s", listener.Addr())
	for {
		select {
		case <-hup:
			runtime.checkFile(ctx, path, true)
		case <-changes.C:
			runtime.checkFile(ctx, path, false)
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
}
