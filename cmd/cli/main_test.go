package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"kiettran.site/portfolio/internal/database"
)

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
