package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"

	"github.com/withnic/rikki/internal/cli"
)

const e2eFeaturePath = "internal/features/create_user/"

func TestProjectE2E(t *testing.T) {
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		t.Run(mode, func(t *testing.T) {
			var args []string
			if mode != "postgres" {
				args = append(args, "--db", mode)
			}
			project := initE2EProject(t, args...)
			runE2ECommand(t, 0, "add", "create_user")
			runE2ECommand(t, 0, "add", "get_user")
			runE2ECommand(t, 0, "bind")
			runE2ECommand(t, 0, "check")
			list, _ := runE2ECommand(t, 0, "list")
			create, get := strings.Index(list, "create_user\n"), strings.Index(list, "get_user\n")
			if create != 0 || get <= create {
				t.Fatalf("unexpected feature list: %s", list)
			}
			assertGeneratedSources(t, project)
			runArchitectureTest(t, project, 0)

			core := e2eFeaturePath + "core.go"
			importLine := editE2EFile(t, core, "import ",
				"import _ \"net/http\"\nimport _ \"demo/internal/features/get_user\"\nimport ")
			executeLine := editE2EFile(t, core, "func Execute(", "func Execute(extra string, ")
			extra := e2eFeaturePath + "extra.go"
			if err := os.WriteFile(filepath.FromSlash(extra), []byte("package create_user\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			otherDriver := "go.mongodb.org/mongo-driver/v2 v2.1.0"
			if mode == "mongo" {
				otherDriver = "github.com/jackc/pgx/v5 v5.7.5"
			}
			requireLine := editE2EFile(t, "go.mod", "\nrequire ",
				"\nrequire example.com/disallowed v1.0.0\nrequire "+otherDriver+" // indirect\nrequire ") + 1
			_, cliOutput := runE2ECommand(t, 1, "check")
			testOutput := runArchitectureTest(t, project, 1)

			want := []string{
				fmt.Sprintf("go.mod:%d: [ARCH005] direct requirement", requireLine),
				fmt.Sprintf("go.mod:%d: [ARCH005] driver", requireLine+1),
				fmt.Sprintf("%s:%d: [ARCH003] forbidden import \"net/http\"", core, importLine),
				fmt.Sprintf("%s:%d: [ARCH004] direct import of feature \"get_user\"", core, importLine+1),
				fmt.Sprintf("%s:%d: [ARCH002] missing or invalid func Execute", core, executeLine),
				extra + ":1: [ARCH001] unexpected Go file",
			}
			diagnostics := strings.Split(strings.TrimSuffix(cliOutput, "\n"), "\n")
			if len(diagnostics) != len(want) || strings.Count(testOutput, " — ") != len(want) {
				t.Fatalf("unexpected diagnostics:\nCLI:\n%s\ngenerated test:\n%s", cliOutput, testOutput)
			}
			for i, prefix := range want {
				diagnostic := diagnostics[i]
				_, hint, ok := strings.Cut(diagnostic, " — ")
				if !strings.HasPrefix(diagnostic, prefix) || !ok || hint == "" ||
					!strings.Contains(testOutput, diagnostic+"\n") {
					t.Errorf("want matching diagnostics for %q; CLI: %q\ngenerated test:\n%s", prefix, diagnostic, testOutput)
				}
			}
		})
	}
}

func TestProjectRejectsPathEscapes(t *testing.T) {
	project := initE2EProject(t)
	outside := t.TempDir()
	configFile := filepath.Join(project, "rikki.json")
	original, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(original, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path string }{
		{"parent", "../outside"},
		{"absolute", filepath.ToSlash(filepath.Join(outside, "outside"))},
		{"backslash", `internal\outside`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := filepath.Dir(project)
			before := snapshotProject(t, parent)
			runE2ECommand(t, 1, "new", tc.path)
			runE2ECommand(t, 1, "add", tc.path)
			if !maps.Equal(before, snapshotProject(t, parent)) {
				t.Fatal("rejected path modified the filesystem")
			}
			cfg["features_dir"] = tc.path
			invalid, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(configFile, invalid, 0o644); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(configFile, original, 0o644); err != nil {
					t.Error(err)
				}
			})
			assertBoundaryFailure(t, project, "features_dir: unsafe relative path")
		})
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("outside directory changed: %v, %v", entries, err)
	}
}

func TestProjectRejectsFeatureSymlinkEscape(t *testing.T) {
	project := initE2EProject(t)
	runE2ECommand(t, 0, "add", "create_user")
	const link = "internal/features/escaped"
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.FromSlash(link)); err != nil {
		const windowsPrivilegeNotHeld = syscall.Errno(1314)
		if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || errors.Is(err, windowsPrivilegeNotHeld)) {
			t.Skipf("symlink permission unavailable: %v", err)
		}
		t.Fatal(err)
	}
	assertBoundaryFailure(t, project, fmt.Sprintf("path %q resolves outside the project root", link))
}

func initE2EProject(t *testing.T, flags ...string) string {
	t.Helper()
	parent := t.TempDir()
	useWorkingDir(t, parent)
	runE2ECommand(t, 0, append([]string{"new", "demo"}, flags...)...)
	project := filepath.Join(parent, "demo")
	if err := os.Chdir(project); err != nil {
		t.Fatal(err)
	}
	return project
}

func assertGeneratedSources(t *testing.T, project string) {
	t.Helper()
	err := filepath.WalkDir(project, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		src, err := os.ReadFile(filename)
		if err != nil {
			return err
		}
		if bytes.ContainsRune(src, '\r') || !utf8.Valid(src) || bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
			return fmt.Errorf("%s: expected UTF-8 without BOM and LF line endings", filename)
		}
		if filepath.Ext(filename) == ".go" {
			_, err = parser.ParseFile(token.NewFileSet(), filename, src, parser.SkipObjectResolution)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertBoundaryFailure(t *testing.T, project, message string) {
	t.Helper()
	_, cliOutput := runE2ECommand(t, 1, "check")
	testOutput := runArchitectureTest(t, project, 1)
	if !strings.Contains(cliOutput, message) || !strings.Contains(testOutput, message) {
		t.Fatalf("expected %q in both diagnostics:\nCLI:\n%s\ngenerated test:\n%s", message, cliOutput, testOutput)
	}
}

func runArchitectureTest(t *testing.T, project string, want int) string {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-run", "^TestArchitecture$", ".")
	cmd.Dir = project
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off",
		"GOVCS=*:off", "GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=")
	output, err := cmd.CombinedOutput()
	if err == nil && want == 0 {
		return string(output)
	}
	var exit *exec.ExitError
	if want != 0 && errors.As(err, &exit) && exit.ExitCode() == want {
		return string(output)
	}
	t.Fatalf("go test exit wanted %d, got %v\n%s", want, err, output)
	return ""
}

func runE2ECommand(t *testing.T, want int, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Run(args, &stdout, &stderr); code != want {
		t.Fatalf("rikki %v = %d, want %d; stdout=%q stderr=%q", args, code, want, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

func editE2EFile(t *testing.T, file, old, replacement string) int {
	t.Helper()
	file = filepath.FromSlash(file)
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	before, after, found := strings.Cut(string(src), old)
	if !found {
		t.Fatalf("%s: expected to find %q", file, old)
	}
	if err := os.WriteFile(file, []byte(before+replacement+after), 0o644); err != nil {
		t.Fatal(err)
	}
	return strings.Count(before, "\n") + 1
}
