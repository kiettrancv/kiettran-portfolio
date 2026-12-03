package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveRoundTrip(t *testing.T) {
	t.Setenv("BACKUP_MAX_BYTES", "")
	dir := t.TempDir()
	sources := map[string]string{
		"portfolio.db":       "synthetic database fixture",
		"compose.yaml":       "services: {}",
		"media/server.webp":  "synthetic media fixture",
		"private/import.txt": "synthetic private source",
	}
	for name, data := range sources {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(dir, "backup.tar.gz")
	if err := pack(dir, filepath.Join(dir, "portfolio.db"), archive, "test-image", filepath.Join(dir, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(bytes))
	if err := unpack(archive, fmt.Sprintf("%064x", 1), filepath.Join(dir, "bad-checksum")); err == nil {
		t.Fatal("restore accepted a mismatched digest")
	}
	restore := filepath.Join(dir, "restored")
	if err := unpack(archive, digest, restore); err != nil {
		t.Fatal(err)
	}
	sources["release.txt"] = "test-image\n"
	for name, expected := range sources {
		data, err := os.ReadFile(filepath.Join(restore, name))
		if err != nil || string(data) != expected {
			t.Errorf("restore %s = %q, %v", name, data, err)
		}
	}
	if err := unpack(archive, digest, restore); err == nil {
		t.Fatal("restore accepted an existing destination")
	}
	t.Setenv("BACKUP_MAX_BYTES", "12")
	if err := unpack(archive, digest, filepath.Join(dir, "over-budget")); err == nil || !strings.Contains(err.Error(), "size or entry limit") {
		t.Fatalf("restore did not reject a backup over the extraction budget: %v", err)
	}
	if err := pack(dir, filepath.Join(dir, "portfolio.db"), filepath.Join(dir, "too-large.tgz"), "test-image", filepath.Join(dir, "compose.yaml")); err == nil {
		t.Fatal("archive writer accepted the same data over the byte budget")
	}
}

func TestArchiveBudgetCapsNumberOfEntries(t *testing.T) {
	budget := archiveBudget{remaining: 4, entries: maxBackupEntries - 1}
	if err := budget.take(0); err != nil {
		t.Fatal(err)
	}
	if err := budget.take(0); err == nil {
		t.Fatal("archive accepted more than the entry budget")
	}
}
