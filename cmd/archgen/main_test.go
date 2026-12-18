package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplateIsCurrent(t *testing.T) {
	root, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	want, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(templatePath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("architecture test template is stale: run go generate ./cmd/archgen")
	}
}

func TestFindRepoRoot(t *testing.T) {
	fromPkg, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	fromRoot, err := findRepoRoot(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if fromPkg != fromRoot {
		t.Fatalf("findRepoRoot mismatch: %q vs %q", fromPkg, fromRoot)
	}
	if _, err := findRepoRoot(t.TempDir()); err == nil {
		t.Fatal("expected error outside rikki repository")
	}
}
