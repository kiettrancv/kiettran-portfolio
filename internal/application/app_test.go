package application

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/content"
)

func TestDraftOnlyStartupAndDemoIsolation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := config.Parse(func(key string) string {
		if key == "DATA_DIR" {
			return dir
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_ENABLED", "false")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	app, err := Open(ctx, cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := content.Seed(ctx, app.Store, false); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/", "/about", "/projects", "/experience", "/skills", "/education", "/certifications", "/resume", "/contact", "/privacy", "/robots.txt", "/sitemap.xml", "/healthz", "/readyz", "/admin/login"} {
		w := httptest.NewRecorder()
		app.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, route, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", route, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "Ho Chi Minh City Open University") {
			t.Fatalf("draft content on %s", route)
		}
	}
	for _, route := range []string{"/projects/self-hosted-harbor-container-registry", "/notes", "/notes/private", "/missing"} {
		w := httptest.NewRecorder()
		app.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, route, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s returned %d", route, w.Code)
		}
	}

	if err := content.Audit(ctx, app.Store.DB, "seed.demo", "development"); err != nil {
		t.Fatal(err)
	}
	cfg.Env, cfg.BaseURL, cfg.Secure = "production", "https://example.invalid", true
	if production, err := Open(ctx, cfg, log); err == nil {
		production.Close()
		t.Fatal("production accepted a demo database")
	}
}
