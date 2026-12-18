package fssafe

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestFindProjectRoot(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "internal", "features")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "rikki.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := FindProjectRoot(nested)
	if err != nil || got != want {
		t.Fatalf("FindProjectRoot = %q, %v, want %q", got, err, want)
	}
}

func TestResolveWithinRoot(t *testing.T) {
	root := t.TempDir()
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ResolveWithinRoot(root, "internal/features/example")
	want := filepath.Join(canonical, "internal", "features", "example")
	if err != nil || got != want {
		t.Fatalf("ResolveWithinRoot = %q, %v, want %q", got, err, want)
	}
	for _, invalid := range []string{"../outside", "internal/../outside", "/etc/passwd", `a\..\..\b`, "a\x00b", "C:/Windows", "C:relative"} {
		if _, err := ResolveWithinRoot(root, invalid); err == nil {
			t.Errorf("unsafe path accepted: %q", invalid)
		}
	}
}

func TestWriteFileLF(t *testing.T) {
	root := t.TempDir()
	if err := WriteFileLF(root, "example.txt", []byte("first\r\nsecond\rthird\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "example.txt"))
	if err != nil || string(data) != "first\nsecond\nthird\n" {
		t.Fatalf("file = %q, %v", data, err)
	}
}

func TestReadFile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(root, "sub/hello.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("ReadFile = %q, %v", got, err)
	}
	if _, err := ReadFile(root, "sub"); err == nil {
		t.Error("directory accepted by ReadFile")
	}
	if _, err := ReadFile(root, "sub/missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file error = %v, want os.ErrNotExist", err)
	}
}

func TestSymlinkEscape(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	external := filepath.Join(outside, "external.txt")
	if err := os.WriteFile(external, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"dir": outside, "file": external, "dangling": filepath.Join(outside, "missing"),
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			const windowsPrivilegeNotHeld = syscall.Errno(1314)
			if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || errors.Is(err, windowsPrivilegeNotHeld)) {
				t.Skipf("symlink permission unavailable: %v", err)
			}
			t.Fatal(err)
		}
	}
	for _, path := range []string{"dir/external.txt", "dir/missing.txt", "file", "dangling"} {
		if _, err := ResolveWithinRoot(root, path); err == nil {
			t.Errorf("escaped symlink accepted: %s", path)
		}
		if err := WriteFileLF(root, path, []byte("changed"), 0o600); err == nil {
			t.Errorf("escaped write accepted: %s", path)
		}
	}
	data, err := os.ReadFile(external)
	if err != nil || string(data) != "original" {
		t.Fatalf("external file = %q, %v", data, err)
	}
}
