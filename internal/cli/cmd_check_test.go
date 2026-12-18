package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkFeaturePath = "internal/features/create_user/"

func TestCheckGeneratedProject(t *testing.T) {
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		t.Run(mode, func(t *testing.T) {
			startCheckProject(t, mode)
			stdout, stderr := runCheckCLI(t, 0, "check")
			if stdout != "Architecture check passed.\n" || stderr != "" {
				t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
			}
		})
	}
}

func TestCheckGeneratedViolations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		file   string
		rule   string
		mutate func(*testing.T) int
	}{
		{"core import", checkFeaturePath + "core.go", "ARCH003", func(t *testing.T) int {
			return editCheckFile(t, checkFeaturePath+"core.go", "import ", "import _ \"net/http\"\nimport ")
		}},
		{"extra file", checkFeaturePath + "extra.go", "ARCH001", func(t *testing.T) int {
			if err := os.WriteFile(checkFeaturePath+"extra.go", []byte("package create_user\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return 1
		}},
		{"subdirectory", checkFeaturePath + "nested", "ARCH001", func(t *testing.T) int {
			if err := os.Mkdir(checkFeaturePath+"nested", 0o755); err != nil {
				t.Fatal(err)
			}
			return 1
		}},
		{"handle signature", checkFeaturePath + "handler.go", "ARCH002", func(t *testing.T) int {
			return editCheckFile(t, checkFeaturePath+"handler.go",
				"func Handle(uc UseCase) http.HandlerFunc", "func Handle(uc UseCase) http.Handler")
		}},
		{"route wildcard syntax", checkFeaturePath + "handler.go", "ARCH002", func(t *testing.T) int {
			return editCheckFile(t, checkFeaturePath+"handler.go",
				"const RoutePattern = \"POST /api/v1/create_user\"", "const RoutePattern = \"POST /{bad-name}\"")
		}},
		{"feature import", checkFeaturePath + "core.go", "ARCH004", func(t *testing.T) int {
			runCheckCLI(t, 0, "add", "delete_user")
			return editCheckFile(t, checkFeaturePath+"core.go", "import ",
				"import _ \"demo/internal/features/delete_user\"\nimport ")
		}},
		{"disallowed require", "go.mod", "ARCH005", func(t *testing.T) int {
			return editCheckFile(t, "go.mod", "go 1.23", "require example.com/disallowed v1.0.0\n\ngo 1.23")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			startCheckProject(t, "postgres")
			line := tc.mutate(t)
			stdout, stderr := runCheckCLI(t, 1, "check")
			prefix := fmt.Sprintf("%s:%d: [%s] ", tc.file, line, tc.rule)
			message, ok := strings.CutPrefix(stderr, prefix)
			reason, hint, separated := strings.Cut(strings.TrimSuffix(message, "\n"), " — ")
			if stdout != "" || !ok || !separated || reason == "" || hint == "" || strings.Count(stderr, "\n") != 1 {
				t.Fatalf("expected one violation starting with %q, stdout=%q stderr=%q", prefix, stdout, stderr)
			}
		})
	}
}

func TestCheckSyntaxError(t *testing.T) {
	startCheckProject(t, "postgres")
	file := checkFeaturePath + "core.go"
	if err := os.WriteFile(file, []byte("package create_user\n//line other.go:42\nfunc @\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := runCheckCLI(t, 1, "check")
	if stdout != "" || !strings.Contains(stderr, file+":3: Go syntax error:") {
		t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
	}
}

func startCheckProject(t *testing.T, mode string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Error(err)
		}
	})
	runCheckCLI(t, 0, "new", "demo", "--db", mode)
	if err := os.Chdir(filepath.Join(dir, "demo")); err != nil {
		t.Fatal(err)
	}
	runCheckCLI(t, 0, "add", "create_user")
	runCheckCLI(t, 0, "bind")
}

func runCheckCLI(t *testing.T, want int, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, &stdout, &stderr); code != want {
		t.Fatalf("rikki %v = %d, want %d, stdout=%q stderr=%q", args, code, want, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

func editCheckFile(t *testing.T, file, old, replacement string) int {
	t.Helper()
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
