package content

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/database"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "portfolio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for range 2 {
		if err := database.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	return &Store{DB: db}
}

func TestPublicationAndRestore(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	rec, err := s.Save(ctx, Record{Kind: "projects", Title: "Lab", Enabled: true, Summary: "First draft"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublicOne(ctx, "projects", "lab"); !errors.Is(err, ErrMissing) {
		t.Fatalf("draft public: %v", err)
	}
	if err := s.SetPublication(ctx, rec.ID, rec.Version, true); err != nil {
		t.Fatal(err)
	}
	old := rec
	rec.Summary = "Second draft"
	rec, err = s.Save(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, old); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	public, err := s.PublicOne(ctx, "projects", "lab")
	if err != nil || public.Summary != old.Summary {
		t.Fatalf("publication changed: %v %v", public, err)
	}
	revisions, err := s.Revisions(ctx, rec.ID)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("expected revision: %v %v", revisions, err)
	}
	restored, err := s.Restore(ctx, revisions[0].ID, rec.Version)
	if err != nil || restored.Summary != old.Summary || restored.Version <= rec.Version {
		t.Fatalf("restore failed: %v %v", restored, err)
	}
	if err := s.Archive(ctx, rec.ID, restored.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublicOne(ctx, "projects", "lab"); !errors.Is(err, ErrMissing) {
		t.Fatalf("archived record public: %v", err)
	}
}

func TestSnapshotRedactionAndSlug(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	profile, err := s.Save(ctx, Record{Kind: "profile", Title: "Trần Tuấn Kiệt", Enabled: true, Fields: map[string]string{"email": "private@example.invalid", "show_email": "false"}})
	if err != nil || profile.Slug != "tran-tuan-kiet" {
		t.Fatalf("save: %v %v", profile, err)
	}
	if err := s.SetPublication(ctx, profile.ID, profile.Version, true); err != nil {
		t.Fatal(err)
	}
	t.Run("public redaction", func(t *testing.T) {
		published, err := s.PublicOne(ctx, "profile", profile.Slug)
		if err != nil || published.Fields["email"] != "" {
			t.Fatalf("public contact: %v %v", published, err)
		}
	})
	t.Run("draft retained", func(t *testing.T) {
		draft, err := s.Draft(ctx, profile.ID)
		if err != nil || draft.Fields["email"] != "private@example.invalid" {
			t.Fatalf("draft contact: %v %v", draft, err)
		}
	})
}

func TestMarkdownDoesNotExecuteMarkup(t *testing.T) {
	out := string(Markdown("# Title\n\n<script>content</script>\n\n[bad](javascript:alert%281%29)\n\n![tracking](https://example.invalid/pixel)\n\n```go\nfmt.Println(\"hi\")\n```"))
	for _, bad := range []string{"<script", "javascript:", "<img", "example.invalid"} {
		if strings.Contains(out, bad) {
			t.Errorf("found %q in %s", bad, out)
		}
	}
	if !strings.Contains(out, "<h1>Title</h1>") || !strings.Contains(out, "language-go") {
		t.Errorf("lost safe rendering: %s", out)
	}
}

func TestOwnerSeedStaysPrivate(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := Seed(ctx, s, false); err != nil {
		t.Fatal(err)
	}
	first, _ := s.Drafts(ctx, "projects")
	if len(first) != 8 {
		t.Fatalf("draft count %d", len(first))
	}
	if err := Seed(ctx, s, false); err != nil {
		t.Fatal(err)
	}
	public, err := s.Public(ctx, "projects")
	if err != nil || len(public) != 0 {
		t.Fatalf("seed published: %v %v", public, err)
	}
}

func TestBulkPublicationIsAtomic(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	first, err := s.Save(ctx, Record{Kind: "projects", Title: "First sample", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Save(ctx, Record{Kind: "projects", Title: "Second sample", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	batch := []Publication{{ID: first.ID, Version: first.Version}, {ID: second.ID, Version: second.Version + 1}}
	if err := s.SetPublications(ctx, "projects", batch, true); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected a stale approval error, got %v", err)
	}
	if _, err := s.PublicOne(ctx, "projects", first.Slug); !errors.Is(err, ErrMissing) {
		t.Fatalf("partial batch committed: %v", err)
	}
	batch[1].Version = second.Version
	if err := s.SetPublications(ctx, "projects", batch, true); err != nil {
		t.Fatal(err)
	}
	public, err := s.Public(ctx, "projects")
	if err != nil || len(public) != 2 {
		t.Fatalf("batch got %d records: %v", len(public), err)
	}
}
