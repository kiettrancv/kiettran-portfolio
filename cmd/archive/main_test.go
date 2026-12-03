package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveRoundTrip(t *testing.T) {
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
}
