package application

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"kiettran.site/portfolio/internal/admin"
	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
	"kiettran.site/portfolio/internal/httpservice"
	"kiettran.site/portfolio/internal/importer"
	"kiettran.site/portfolio/internal/media"
	"kiettran.site/portfolio/internal/public"
)

type Application struct {
	Handler http.Handler
	Store   *content.Store
	Media   *media.Library
	db      *sql.DB
}

func Open(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Application, error) {
	db, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	app, err := configure(ctx, db, cfg, logger)
	if err != nil {
		db.Close()
	}
	return app, err
}

func configure(ctx context.Context, db *sql.DB, cfg config.Config, logger *slog.Logger) (*Application, error) {
	if err := database.Migrate(ctx, db); err != nil {
		return nil, fmt.Errorf("database migration: %w", err)
	}
	if cfg.Env == "production" {
		var demo bool
		err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM audit_logs WHERE action='seed.demo')").Scan(&demo)
		if err != nil {
			return nil, fmt.Errorf("check database environment: %w", err)
		}
		if demo {
			return nil, fmt.Errorf("a development demo database cannot be used in production")
		}
	}
	for _, dir := range []string{cfg.PrivateDir, cfg.BackupDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	store := &content.Store{DB: db}
	library, err := media.New(db, cfg.MediaDir, cfg.MaxUpload)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	httpservice.Health(mux, db)
	public.Register(mux, store, cfg.BaseURL)
	mux.HandleFunc("GET /media/{id}", func(w http.ResponseWriter, r *http.Request) { library.Serve(w, r, r.PathValue("id"), true) })
	panel := admin.New(cfg, store, library, logger, func(w http.ResponseWriter, r *http.Request, rec content.Record) {
		public.Preview(w, r, store, cfg.BaseURL, rec)
	})
	ai, err := importer.LoadAI(os.Getenv)
	if err != nil {
		return nil, err
	}
	if err := importer.Register(panel.Mux, store, panel.Render, admin.CSRF, importer.Config{
		PrivateDir: cfg.PrivateDir, MaxUpload: cfg.MaxUpload, Concurrency: cfg.ImportConcurrency,
		SourceRetention: cfg.SourceRetention, HistoryRetention: cfg.HistoryRetention, AI: ai,
	}); err != nil {
		return nil, fmt.Errorf("import studio: %w", err)
	}
	panel.Mount(mux)
	return &Application{Handler: httpservice.Wrap(mux, logger, cfg.Secure), Store: store, Media: library, db: db}, nil
}

func (a *Application) Close() error { return a.db.Close() }

func (a *Application) Server(address string) *http.Server {
	return &http.Server{
		Addr: address, Handler: a.Handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 75 * time.Second, WriteTimeout: 100 * time.Second,
		IdleTimeout: 45 * time.Second, MaxHeaderBytes: 32 << 10,
	}
}
