package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kiettran.site/portfolio/internal/application"
	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/importer"
)

func main() {
	if importer.RunWorker(os.Args[1:], os.Stdin, os.Stdout) {
		return
	}
	if err := run(); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	signals, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer release()
	startup, cancel := context.WithTimeout(signals, 15*time.Second)
	app, err := application.Open(startup, cfg, log)
	cancel()
	if err != nil {
		return err
	}
	defer app.Close()
	server := app.Server(cfg.Address())
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	log.Info("server listening", "address", cfg.Address(), "environment", cfg.Env)
	select {
	case err := <-stopped:
		return err
	case <-signals.Done():
		release()
	}
	ctx, stop := context.WithTimeout(context.Background(), 25*time.Second)
	defer stop()
	if err := server.Shutdown(ctx); err != nil {
		server.Close()
		return err
	}
	if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("server shutdown complete")
	return nil
}
