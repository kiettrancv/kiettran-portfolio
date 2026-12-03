package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/database"
)

func TestValidateChecksAIWithoutCreatingData(t *testing.T) {
	data := filepath.Join(t.TempDir(), "untouched")
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_BASE_URL", "https://example.invalid")
	t.Setenv("DATA_DIR", data)
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("AI_PROVIDER", "openai-compatible")
	t.Setenv("AI_BASE_URL", "http://example.invalid")
	if err := run(context.Background(), []string{"validate"}, nil); err == nil || !strings.Contains(err.Error(), "AI_BASE_URL") {
		t.Fatalf("invalid AI configuration was not reported: %v", err)
	}
	t.Setenv("AI_ENABLED", "false")
	if err := run(context.Background(), []string{"validate"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatalf("preflight touched the data directory: %v", err)
	}
}

func TestSnapshotVerifiesWithoutClobbering(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	source := filepath.Join(dir, "initial.db")
	db, err := database.Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	copy := filepath.Join(dir, "recovery.db")
	if err := snapshot(ctx, source, copy); err != nil {
		t.Fatal(err)
	}
	if err := database.Verify(ctx, copy); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(copy)
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot(ctx, source, copy); err == nil {
		t.Fatal("snapshot replaced an existing destination")
	}
	afterFailure, err := os.ReadFile(copy)
	if err != nil || string(afterFailure) != string(original) {
		t.Fatalf("existing snapshot changed after second attempt: %v", err)
	}
}
