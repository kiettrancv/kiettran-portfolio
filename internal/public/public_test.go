package public

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
)

func TestPortfolioPublicRoutesAndDraftBoundary(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "portfolio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := &content.Store{DB: db}
	if err := content.Seed(ctx, store, true); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, store, "https://portfolio.example")
	get := func(path string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		return res
	}
	for path, want := range map[string]string{
		"/": "Alex Morgan", "/projects?category=Networking": "On-premise Network Lab", "/projects/registry-lab": "Teams need",
		"/about": "synthetic example", "/experience": "Example Systems", "/skills": "Operating Systems", "/education": "Example University",
		"/certifications": "Certifications", "/resume": "Experience", "/contact": "mailto:alex@example.invalid", "/privacy": "third-party analytics",
		"/notes": "Published notes", "/robots.txt": "Disallow: /admin", "/sitemap.xml": "https://portfolio.example/projects/registry-lab",
	} {
		if res := get(path); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), want) {
			t.Errorf("GET %s: status %d, expected text %q", path, res.Code, want)
		}
	}
	if res := get("/projects?category=Networking"); strings.Contains(res.Body.String(), "Self-hosted Container Registry") {
		t.Fatal("category filter kept an unrelated project")
	}
	home := get("/")
	cssPath := regexp.MustCompile("href=\"([^\"]+/site[.]css)\"").FindStringSubmatch(home.Body.String())
	if len(cssPath) != 2 {
		t.Fatal("homepage did not link a stylesheet")
	}
	if css := get(cssPath[1]); css.Code != http.StatusOK || !strings.Contains(css.Header().Get("Cache-Control"), "immutable") || !strings.Contains(css.Body.String(), "@font-face") {
		t.Fatalf("stylesheet returned %d (%v)", css.Code, css.Header())
	}
	cached := httptest.NewRecorder()
	ifNoneMatch := httptest.NewRequest(http.MethodGet, "/", nil)
	ifNoneMatch.Header.Set("If-None-Match", home.Header().Get("ETag"))
	mux.ServeHTTP(cached, ifNoneMatch)
	if cached.Code != http.StatusNotModified {
		t.Errorf("conditional home status %d", cached.Code)
	}

	draft, err := store.Save(ctx, content.Record{Kind: "projects", Title: "Private draft", Enabled: true, Body: "```go\npackage sample\n```"})
	if err != nil {
		t.Fatal(err)
	}
	public := get("/projects/private-draft")
	if public.Code != http.StatusNotFound || strings.Contains(public.Body.String(), draft.Title) {
		t.Fatalf("draft route: status %d", public.Code)
	}
	preview := httptest.NewRecorder()
	Preview(preview, httptest.NewRequest(http.MethodGet, "/admin/preview/1", nil), store, "https://portfolio.example", draft)
	if preview.Code != http.StatusOK || preview.Header().Get("X-Robots-Tag") != "noindex, nofollow" ||
		!strings.Contains(preview.Body.String(), "Draft preview") || !strings.Contains(preview.Body.String(), "prism.min.js") {
		t.Fatalf("preview: status %d", preview.Code)
	}
	if strings.Contains(home.Body.String(), "prism.min.js") {
		t.Error("the homepage loaded highlighting without code")
	}
}
