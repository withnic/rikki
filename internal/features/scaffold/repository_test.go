package scaffold

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"
)

func TestFileStoreLinkErrors(t *testing.T) {
	files := []GeneratedFile{{Path: "AGENTS.md", Data: []byte("guide\r\n")}}
	links := []LinkSpec{
		{Source: "AGENTS.md", Target: "CLAUDE.md"},
		{Source: "AGENTS.md", Target: "GEMINI.md"},
	}
	unsupported := syscall.EOPNOTSUPP
	if runtime.GOOS == "windows" {
		unsupported = syscall.Errno(50) // ERROR_NOT_SUPPORTED
	}

	t.Run("unsupported copies both aliases and warns", func(t *testing.T) {
		store := FileStore{
			ParentDir: t.TempDir(),
			link: func(source, target string) error {
				return &os.LinkError{Op: "link", Old: source, New: target, Err: unsupported}
			},
		}
		warnings, err := store.CreateProject("demo", files, links)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"hard links unavailable; copied AGENTS.md to CLAUDE.md",
			"hard links unavailable; copied AGENTS.md to GEMINI.md",
		}
		if !slices.Equal(warnings, want) {
			t.Fatalf("warnings = %q, want %q", warnings, want)
		}
		for _, name := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
			data, err := os.ReadFile(filepath.Join(store.ParentDir, "demo", name))
			if err != nil || string(data) != "guide\n" {
				t.Errorf("%s = %q, error = %v", name, data, err)
			}
		}
	})

	t.Run("IO failure removes partial project", func(t *testing.T) {
		store := FileStore{
			ParentDir: t.TempDir(),
			link: func(source, target string) error {
				return &os.LinkError{Op: "link", Old: source, New: target, Err: syscall.EIO}
			},
		}
		warnings, err := store.CreateProject("demo", files, links)
		if !errors.Is(err, syscall.EIO) || len(warnings) != 0 {
			t.Fatalf("warnings = %q, error = %v, want I/O failure without warnings", warnings, err)
		}
		if _, err := os.Lstat(filepath.Join(store.ParentDir, "demo")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("partial project remains: %v", err)
		}
	})
}

func TestFileStoreCleansUpPartialProject(t *testing.T) {
	parent := t.TempDir()
	store := FileStore{ParentDir: parent}
	files := []GeneratedFile{
		{Path: "AGENTS.md", Data: []byte("guide\r\n")},
		{Path: "AGENTS.md/conflict", Data: []byte("cannot be written")},
	}
	if _, err := store.CreateProject("demo", files, nil); err == nil {
		t.Fatal("expected file creation to fail")
	}
	if _, err := os.Lstat(filepath.Join(parent, "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial project remains: %v", err)
	}
	if _, err := store.CreateProject("demo", files[:1], nil); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(parent, "demo", "AGENTS.md"))
	if err != nil || string(data) != "guide\n" {
		t.Fatalf("unexpected file data %q (%v)", data, err)
	}
}

func TestFileStoreInitProject(t *testing.T) {
	files := []GeneratedFile{{Path: "AGENTS.md", Data: []byte("guide\r\n")}}
	links := []LinkSpec{{Source: "AGENTS.md", Target: "CLAUDE.md"}}

	t.Run("allows empty directory with .git", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store := FileStore{ParentDir: dir}
		if _, err := store.InitProject(files, links); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md")); err != nil || string(data) != "guide\n" {
			t.Fatalf("AGENTS.md = %q (%v)", data, err)
		}
		if data, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD")); err != nil || string(data) != "ref: refs/heads/main\n" {
			t.Fatalf(".git/HEAD changed: %q (%v)", data, err)
		}
	})

	t.Run("rejects non-empty directory without modifying files", func(t *testing.T) {
		dir := t.TempDir()
		existing := filepath.Join(dir, "README.md")
		if err := os.WriteFile(existing, []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store := FileStore{ParentDir: dir}
		if _, err := store.InitProject(files, links); err == nil {
			t.Fatal("expected non-empty directory error")
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected file written: %v", err)
		}
		if data, err := os.ReadFile(existing); err != nil || string(data) != "keep\n" {
			t.Fatalf("existing file changed: %q (%v)", data, err)
		}
	})

	t.Run("cleans up partial writes while preserving .git", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		store := FileStore{ParentDir: dir}
		badFiles := []GeneratedFile{
			{Path: "AGENTS.md", Data: []byte("guide\n")},
			{Path: "AGENTS.md/conflict", Data: []byte("cannot write")},
		}
		if _, err := store.InitProject(badFiles, links); err == nil {
			t.Fatal("expected init failure")
		}
		if _, err := os.Lstat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("partial file remains: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			t.Fatalf(".git was removed: %v", err)
		}
	})
}
