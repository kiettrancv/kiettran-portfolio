package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/auth"
	"kiettran.site/portfolio/internal/backupfile"
	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
)

const usage = "usage: portfolio-cli validate | migrate | owner set USERNAME | seed [--demo] | healthcheck [--ready] | snapshot ABSOLUTE_PATH | verify-db PATH | audit backup|restore"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, input io.Reader) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] == "verify-db" && len(args) == 2 {
		return database.Verify(ctx, args[1])
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	switch args[0] {
	case "validate":
		if len(args) == 1 {
			_, err := config.ParseAI(os.Getenv)
			return err
		}
	case "healthcheck":
		if len(args) == 1 {
			return probe(ctx, cfg.Port, "/healthz")
		}
		if len(args) == 2 && args[1] == "--ready" {
			return probe(ctx, cfg.Port, "/readyz")
		}
	case "snapshot":
		if len(args) == 2 {
			return snapshot(ctx, cfg.DBPath, args[1])
		}
	default:
		return runDatabaseCommand(ctx, cfg, args, input)
	}
	return errors.New(usage)
}

func runDatabaseCommand(ctx context.Context, cfg config.Config, args []string, input io.Reader) error {
	var password string
	switch args[0] {
	case "migrate":
		if len(args) != 1 {
			return errors.New(usage)
		}
	case "owner":
		if len(args) != 3 || args[1] != "set" {
			return errors.New(usage)
		}
		line, err := bufio.NewReader(io.LimitReader(input, 1025)).ReadString('\n')
		if err != nil || len(line) > 1024 {
			return errors.New("provide one password line on standard input")
		}
		password = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	case "seed":
		if len(args) > 2 || (len(args) == 2 && args[1] != "--demo") {
			return errors.New(usage)
		}
		if len(args) == 2 && cfg.Env != "development" {
			return errors.New("demo seeding requires APP_ENV=development")
		}
	case "audit":
		if len(args) != 2 || (args[1] != "backup" && args[1] != "restore") {
			return errors.New(usage)
		}
		if err := regularFile(cfg.DBPath); err != nil {
			return err
		}
	default:
		return errors.New(usage)
	}
	db, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		return err
	}
	switch args[0] {
	case "owner":
		return auth.SetOwner(ctx, db, args[2], password)
	case "seed":
		return content.Seed(ctx, &content.Store{DB: db}, len(args) == 2)
	case "audit":
		return content.Audit(ctx, db, args[1], "operator")
	default:
		return nil
	}
}

func probe(ctx context.Context, port, route string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+route, nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout:       3 * time.Second,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health probe returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func regularFile(name string) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file at %q", name)
	}
	return nil
}

func snapshot(ctx context.Context, source, destination string) error {
	if !filepath.IsAbs(destination) {
		return errors.New("snapshot destination must be absolute")
	}
	if err := regularFile(source); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".snapshot-*.db")
	if err != nil {
		return err
	}
	stage := file.Name()
	defer os.Remove(stage)
	if err := file.Close(); err != nil {
		return err
	}
	db, err := database.Open(ctx, source)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", stage); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	if err := database.Verify(ctx, stage); err != nil {
		return fmt.Errorf("verify snapshot: %w", err)
	}
	return backupfile.Publish(stage, destination)
}
