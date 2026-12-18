package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/cli"
	"github.com/withnic/rikki/internal/shared/config"
)

var featureFiles = []string{"core.go", "feature_test.go", "handler.go", "infra.go"}

func TestAddAndBindProjects(t *testing.T) {
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		t.Run(mode, func(t *testing.T) {
			parent := t.TempDir()
			useWorkingDir(t, parent)
			runPhase3Command(t, 0, "Created", "new", "demo", "--db", mode, "--module", "example.com/demo")
			root := filepath.Join(parent, "demo")
			useWorkingDir(t, filepath.Join(root, "internal"))
			runPhase3Command(t, 0, "Bound 0 features", "bind")
			parseGeneratedGo(t, filepath.Join(root, "internal", "bind_gen.go"))

			cfg, err := config.Read(root)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "sqlite" {
				cfg.FeaturesDir = "internal/slices"
				if err := config.Write(root, cfg); err != nil {
					t.Fatal(err)
				}
			}
			runPhase3Command(t, 0, "create_user", "add", "create_user")
			runPhase3Command(t, 0, "get_user", "add", "get_user")
			runPhase3Command(t, 0, "Bound 2 features", "bind")
			binding := parseGeneratedGo(t, filepath.Join(root, "internal", "bind_gen.go"))
			features := []string{"create_user", "get_user"}
			var generatedFiles []string
			for _, name := range features {
				importPath := cfg.Module + "/" + cfg.FeaturesDir + "/" + name
				if !bytes.Contains(binding, []byte(importPath)) {
					t.Errorf("binding missing import %q", importPath)
				}
				featureDir := filepath.Join(filepath.FromSlash(cfg.FeaturesDir), name)
				entries, err := os.ReadDir(filepath.Join(root, featureDir))
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, entry := range entries {
					names = append(names, entry.Name())
				}
				if !slices.Equal(names, featureFiles) {
					t.Fatalf("%s files = %v, want %v", name, names, featureFiles)
				}
				for _, file := range featureFiles {
					rel := filepath.Join(featureDir, file)
					parseGeneratedGo(t, filepath.Join(root, rel))
					generatedFiles = append(generatedFiles, rel)
				}
			}
			if mode == "sqlite" {
				testSQLitePackage(t, root, append(generatedFiles,
					filepath.Join("internal", "db", "db.go"), filepath.Join("internal", "bind_gen.go"))...)
			}
		})
	}
}

func TestBindIgnoresGoExcludedDirectories(t *testing.T) {
	parent := t.TempDir()
	useWorkingDir(t, parent)
	runPhase3Command(t, 0, "Created", "new", "demo")
	root := filepath.Join(parent, "demo")
	useWorkingDir(t, root)
	runPhase3Command(t, 0, "create_user", "add", "create_user")
	runPhase3Command(t, 0, "Bound 1 features", "bind")
	bindingPath := filepath.Join(root, "internal", "bind_gen.go")
	before := parseGeneratedGo(t, bindingPath)

	for _, name := range []string{".cache", "_tmp", "testdata"} {
		dir := filepath.Join(root, "internal", "features", name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runPhase3Command(t, 0, "Bound 1 features", "bind")
	if !bytes.Equal(before, parseGeneratedGo(t, bindingPath)) {
		t.Fatal("excluded directories changed the generated binding")
	}
}

func TestAddAndBindFailuresPreserveFiles(t *testing.T) {
	parent := t.TempDir()
	useWorkingDir(t, parent)
	for _, args := range [][]string{{"add", "create_user"}, {"bind"}} {
		runPhase3Command(t, 1, "rikki.json not found", args...)
	}
	if got := snapshotProject(t, parent); len(got) != 1 {
		t.Fatalf("commands outside a project created files: %v", got)
	}

	runPhase3Command(t, 0, "Created", "new", "demo")
	root := filepath.Join(parent, "demo")
	useWorkingDir(t, root)
	runPhase3Command(t, 0, "create_user", "add", "create_user")
	runPhase3Command(t, 0, "get_user", "add", "get_user")
	runPhase3Command(t, 0, "Bound 2 features", "bind")
	before := snapshotProject(t, parent)
	runPhase3Command(t, 1, "invalid feature name", "add", "../escape")
	runPhase3Command(t, 1, "already exists", "add", "create_user")
	if !maps.Equal(before, snapshotProject(t, parent)) {
		t.Fatal("failed add modified the filesystem")
	}

	handler := filepath.Join(root, "internal", "features", "get_user", "handler.go")
	original := parseGeneratedGo(t, handler)
	for _, tc := range []struct{ replacement, want string }{
		{`const RoutePattern = "POST /api/v1/create_user"`, "duplicate RoutePattern"},
		{`const RoutePattern = "POST /{broken"`, "invalid or conflicting RoutePattern"},
		{`const RemovedRoute = "POST /api/v1/get_user"`, "RoutePattern constant not found"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			changed := bytes.Replace(original, []byte(`const RoutePattern = "POST /api/v1/get_user"`),
				[]byte(tc.replacement), 1)
			if bytes.Equal(changed, original) {
				t.Fatal("test could not replace RoutePattern")
			}
			if err := os.WriteFile(handler, changed, 0o644); err != nil {
				t.Fatal(err)
			}
			before := snapshotProject(t, parent)
			runPhase3Command(t, 1, tc.want, "bind")
			if !maps.Equal(before, snapshotProject(t, parent)) {
				t.Fatal("failed bind modified existing files")
			}
		})
	}
}

func runPhase3Command(t *testing.T, wantCode int, wantOutput string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, &stdout, &stderr)
	if code != wantCode ||
		(wantCode == 0 && !strings.Contains(stdout.String(), wantOutput)) ||
		(wantCode != 0 && (stdout.Len() != 0 || !strings.Contains(stderr.String(), wantOutput))) {
		t.Fatalf("rikki %v returned %d, stdout=%q stderr=%q, want code %d and %q",
			args, code, &stdout, &stderr, wantCode, wantOutput)
	}
}

func parseGeneratedGo(t *testing.T, path string) []byte {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.ContainsRune(src, '\r') {
		t.Errorf("non-LF newline in %s", path)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), path, src, parser.AllErrors); err != nil {
		t.Fatal(err)
	}
	return src
}

func snapshotProject(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			snapshot[path+string(os.PathSeparator)] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		if err == nil {
			snapshot[path] = string(data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}
