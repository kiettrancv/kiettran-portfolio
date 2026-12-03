package public

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
)

func TestHomepageProjectSelectionUsesPublishedOrder(t *testing.T) {
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "portfolio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store := &content.Store{DB: db}
	var projects []content.Record
	for i := 1; i <= 6; i++ {
		rec, err := store.Save(t.Context(), content.Record{Kind: "projects", Title: fmt.Sprintf("Case fixture %d", i), Position: i, Enabled: true, Featured: i != 1})
		if err != nil {
			t.Fatal(err)
		}
		projects = append(projects, rec)
		if i != 1 {
			if err := store.SetPublication(t.Context(), rec.ID, rec.Version, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	mux := http.NewServeMux()
	Register(mux, store, "https://portfolio.test")
	home := func() string {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
		if res.Code != http.StatusOK {
			t.Fatalf("home returned %d", res.Code)
		}
		return res.Body.String()
	}
	if html := home(); strings.Count(html, "Case fixture") != 4 || !strings.Contains(html, "Case fixture 5") || strings.Contains(html, "Case fixture 6") {
		t.Fatal("expected the first four featured snapshots")
	}
	projectsPage := httptest.NewRecorder()
	mux.ServeHTTP(projectsPage, httptest.NewRequest(http.MethodGet, "/projects", nil))
	if projectsPage.Code != http.StatusOK || !strings.Contains(projectsPage.Body.String(), "Case fixture 6") {
		t.Fatal("the project index must render published cards without optional technologies")
	}
	ids := []string{strconv.FormatInt(projects[5].ID, 10), strconv.FormatInt(projects[0].ID, 10), strconv.FormatInt(projects[2].ID, 10)}
	section, err := store.Save(t.Context(), content.Record{Kind: "sections", Slug: "work", Title: "Curated work", Enabled: true, Fields: map[string]string{"project_ids": strings.Join(ids, ",")}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPublication(t.Context(), section.ID, section.Version, true); err != nil {
		t.Fatal(err)
	}
	html := home()
	first, second := strings.Index(html, "Case fixture 6"), strings.Index(html, "Case fixture 3")
	if first < 0 || second <= first || strings.Contains(html, "Case fixture 1") || strings.Count(html, "Case fixture") != 2 {
		t.Fatal("curated cards must follow owner order and skip draft IDs")
	}
}

func BenchmarkHomepageWithLargeProjectBodies(b *testing.B) {
	db, err := database.Open(b.Context(), filepath.Join(b.TempDir(), "portfolio.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { db.Close() })
	if err := database.Migrate(b.Context(), db); err != nil {
		b.Fatal(err)
	}
	store := &content.Store{DB: db}
	body := strings.Repeat("Synthetic project documentation.\n", 2600)
	for i := range 120 {
		rec, err := store.Save(b.Context(), content.Record{Kind: "projects", Title: fmt.Sprintf("Project fixture %d", i), Body: body, Enabled: true, Featured: i >= 116, Position: i, Fields: map[string]string{"technologies": "Go"}})
		if err != nil {
			b.Fatal(err)
		}
		if err := store.SetPublication(b.Context(), rec.ID, rec.Version, true); err != nil {
			b.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	Register(mux, store, "https://portfolio.test")
	b.ReportAllocs()
	for b.Loop() {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		if response.Code != http.StatusOK {
			b.Fatalf("home returned %d", response.Code)
		}
	}
}
