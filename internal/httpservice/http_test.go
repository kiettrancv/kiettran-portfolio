package httpservice

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"kiettran.site/portfolio/internal/database"
)

func TestHealthAndSecurity(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	Health(mux, db)
	mux.HandleFunc("POST /admin/test", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := Wrap(mux, slog.New(slog.NewTextHandler(io.Discard, nil)), true)
	request := func(method, path, origin string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "https://example.invalid"+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, want)
		}
		for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Strict-Transport-Security", "X-Request-ID"} {
			if w.Header().Get(header) == "" {
				t.Fatalf("missing %s", header)
			}
		}
	}
	request(http.MethodGet, "/healthz", "", http.StatusOK)
	request(http.MethodGet, "/readyz", "", http.StatusServiceUnavailable)
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/readyz", "", http.StatusOK)
	request(http.MethodPost, "/admin/test", "https://unrelated.invalid", http.StatusForbidden)
	request(http.MethodPost, "/admin/test", "https://example.invalid", http.StatusNoContent)
}
