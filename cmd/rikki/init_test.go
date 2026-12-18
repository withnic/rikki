package main

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/cli"
	"github.com/withnic/rikki/internal/shared/config"
)

func useWorkingDir(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Error(err)
		}
	})
}

func TestNewProjects(t *testing.T) {
	dir := t.TempDir()
	useWorkingDir(t, dir)
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		t.Run(mode, func(t *testing.T) {
			name := "demo_" + mode
			module := "example.com/" + name
			args := []string{"new", name, "--db", mode, "--module", module}
			if mode == "sqlite" {
				args = []string{"new", "--db", mode, name, "--module", module}
			}
			var stdout, stderr bytes.Buffer
			if code := cli.Run(args, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Created "+name) {
				t.Fatalf("new exited %d: stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			root := filepath.Join(dir, name)
			cfg, err := config.Read(root)
			if err != nil || cfg.DBMode != mode || cfg.Module != module {
				t.Fatalf("config = %+v, error = %v", cfg, err)
			}
			if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				content, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if bytes.ContainsRune(content, '\r') {
					t.Errorf("non-LF newline in %s", path)
				}
				if filepath.Ext(path) == ".go" {
					_, err = parser.ParseFile(token.NewFileSet(), path, content, parser.AllErrors)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			verifyAgentLinks(t, root, stderr.String())
			if mode == "sqlite" {
				testSQLitePackage(t, root)
			}
		})
	}
}

func verifyAgentLinks(t *testing.T, root, warnings string) {
	t.Helper()
	source := filepath.Join(root, "AGENTS.md")
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(root, "link-probe")
	supportsLinks := os.Link(source, probe) == nil
	if supportsLinks {
		if err := os.Remove(probe); err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []string{"CLAUDE.md", "GEMINI.md"} {
		path := filepath.Join(root, alias)
		content, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(content, want) {
			t.Fatalf("%s differs from AGENTS.md: %v", alias, err)
		}
		linked, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(info, linked) != supportsLinks {
			t.Errorf("%s hard link status differs from filesystem probe", alias)
		}
		if !supportsLinks && !strings.Contains(warnings, "copied AGENTS.md to "+alias) {
			t.Errorf("missing copy warning for %s", alias)
		}
	}
}

// Test the standard-library-only output in isolation from the server and driver.
func testSQLitePackage(t *testing.T, project string, extraFiles ...string) {
	t.Helper()
	dir := t.TempDir()
	goMod, err := os.ReadFile(filepath.Join(project, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	moduleHeader, _, found := bytes.Cut(goMod, []byte("\nrequire "))
	if !found {
		t.Fatal("generated go.mod is missing the SQLite driver requirement")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), moduleHeader, 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join("pkg", "rikki")
	files := []string{"arch_test.go", "rikki.json", filepath.Join(pkg, "error.go"), filepath.Join(pkg, "handler.go"),
		filepath.Join(pkg, "tx.go"), filepath.Join(pkg, "rikki_test.go")}
	for _, rel := range append(files, extraFiles...) {
		target := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(project, rel))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOFLAGS=", "GO111MODULE=on")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated tests failed: %v\n%s", err, out)
	}
}

func TestNewFailurePreservesFilesystem(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "work")
	existing := filepath.Join(dir, "existing")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(existing, "marker")
	if err := os.WriteFile(marker, []byte("preserve me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	useWorkingDir(t, dir)

	for _, args := range [][]string{
		{"../evil"}, {"a/b"}, {".hidden"}, {"existing"}, {"fresh", "--db", "mysql"},
		{"fresh", "--module", "../bad"}, {"fresh", "--module="}, {"fresh", "--db="},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cli.Run(append([]string{"new"}, args...), &stdout, &stderr); code != 1 || stdout.Len() != 0 {
				t.Fatalf("exit = %d, stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			var paths []string
			err := filepath.WalkDir(parent, func(path string, _ fs.DirEntry, err error) error {
				if err == nil {
					rel, relErr := filepath.Rel(parent, path)
					if relErr != nil {
						return relErr
					}
					paths = append(paths, filepath.ToSlash(rel))
				}
				return err
			})
			wantPaths := []string{".", "work", "work/existing", "work/existing/marker"}
			if err != nil || !slices.Equal(paths, wantPaths) {
				t.Fatalf("filesystem changed: %v, error = %v", paths, err)
			}
			if data, err := os.ReadFile(marker); err != nil || string(data) != "preserve me\n" {
				t.Fatalf("existing file changed: %q (%v)", data, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(parent, "evil")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected traversal target: %v", err)
	}
}

func TestInitInPlaceProjects(t *testing.T) {
	t.Run("initializes empty directory with .git", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "demo_inplace")
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		useWorkingDir(t, dir)

		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"init", "--db", "sqlite", "--module", "example.com/demo_inplace"}, &stdout, &stderr); code != 0 ||
			!strings.Contains(stdout.String(), "Initialized demo_inplace") {
			t.Fatalf("init exited %d: stdout=%q stderr=%q", code, &stdout, &stderr)
		}
		cfg, err := config.Read(dir)
		if err != nil || cfg.DBMode != "sqlite" || cfg.Module != "example.com/demo_inplace" {
			t.Fatalf("config = %+v, error = %v", cfg, err)
		}
		verifyAgentLinks(t, dir, stderr.String())

		// Re-running init in the now non-empty directory must fail cleanly.
		stdout.Reset()
		stderr.Reset()
		if code := cli.Run([]string{"init", "--db", "sqlite"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "not empty") {
			t.Fatalf("second init exited %d: stdout=%q stderr=%q", code, &stdout, &stderr)
		}
	})

	t.Run("rejects invalid init flags", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "fresh_dir")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		useWorkingDir(t, dir)

		for _, args := range [][]string{{"--db", "mysql"}, {"--module", "../bad"}, {"--module="}, {"--db="}} {
			var stdout, stderr bytes.Buffer
			if code := cli.Run(append([]string{"init"}, args...), &stdout, &stderr); code != 1 || stdout.Len() != 0 {
				t.Fatalf("init %v exited %d: stdout=%q stderr=%q", args, code, &stdout, &stderr)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("directory modified on failed init: %v (%v)", entries, err)
		}
	})
}
