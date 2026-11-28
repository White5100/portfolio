package routes

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedFromDirFailsOnEmptyDir(t *testing.T) {
	store := NewStore(nil)

	if _, err := store.SeedFromDir(context.Background(), t.TempDir()); err == nil {
		t.Fatal("expected an error for a directory without route files")
	}
}

func TestSeedFromDirFailsOnMissingDir(t *testing.T) {
	store := NewStore(nil)

	if _, err := store.SeedFromDir(context.Background(), filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}

func TestSeedFromDirRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "route.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	store := NewStore(nil)

	if _, err := store.SeedFromDir(context.Background(), dir); err == nil {
		t.Fatal("expected an error for an unparsable route file")
	}
}
