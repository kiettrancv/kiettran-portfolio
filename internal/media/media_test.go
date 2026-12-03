package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
)

func TestMediaVisibilityAndRetention(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(dir, "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	lib, err := New(db, filepath.Join(dir, "media"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store := &content.Store{DB: db}
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	a, err := lib.Upload(ctx, "test image", &encoded)
	if err != nil {
		t.Fatal(err)
	}
	if a.Width != 1 || a.Height != 1 || a.MIME != "image/jpeg" {
		t.Fatalf("unexpected asset: %+v", a)
	}
	assertServe := func(public bool, id string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		lib.Serve(w, httptest.NewRequest(http.MethodGet, "/media/id", nil), id, public)
		if w.Code != status {
			t.Fatalf("serve %v: got %d want %d", public, w.Code, status)
		}
	}
	assertServe(true, a.ID, http.StatusNotFound)
	assertServe(false, a.ID, http.StatusOK)
	assertServe(false, "../../site.db", http.StatusNotFound)
	record, err := store.Save(ctx, content.Record{
		Kind: "projects", Title: "Private image", Enabled: true, Fields: map[string]string{"cover_id": a.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPublication(ctx, record.ID, record.Version, true); err == nil {
		t.Fatal("approved private attachment publication")
	}
	if err := lib.Update(ctx, a.ID, "test image", "example alt", "", true); err != nil {
		t.Fatal(err)
	}
	assertServe(true, a.ID, http.StatusNotFound)
	if err := store.SetPublication(ctx, record.ID, record.Version, true); err != nil {
		t.Fatal(err)
	}
	assertServe(true, a.ID, http.StatusOK)
	if err := store.SetPublication(ctx, record.ID, record.Version, false); err != nil {
		t.Fatal(err)
	}
	assertServe(true, a.ID, http.StatusNotFound)
	if err := lib.Delete(ctx, a.ID); err == nil {
		t.Fatal("deleted media still referenced by draft or revision")
	}
	if _, err := lib.Upload(ctx, "fake image", strings.NewReader("<svg></svg>")); err == nil {
		t.Fatal("accepted SVG")
	}
	if _, err := lib.Upload(ctx, "too big", strings.NewReader(strings.Repeat("0", (1<<20)+1))); err == nil {
		t.Fatal("accepted oversized media")
	}
}
