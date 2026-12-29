package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSchemaGenerationAndReadOnlyCheck(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "schema.json")
	if err := run(context.Background(), path, false); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), path, true); err != nil {
		t.Fatal(err)
	}
	stale := []byte("{}\n")
	if err := os.WriteFile(path, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), path, true); err == nil {
		t.Fatal("stale schema accepted")
	}
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != string(stale) {
		t.Fatal("read-only schema check rewrote the file")
	}
}

func TestCommittedSchema(t *testing.T) {
	t.Parallel()
	if err := run(context.Background(), filepath.Join("..", "..", "schema.json"), true); err != nil {
		t.Fatal(err)
	}
}
