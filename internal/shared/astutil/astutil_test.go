package astutil

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const featureDir = "internal/features/example"

func writeFeatureFile(t *testing.T, root, name, source string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(featureDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseFeature(t *testing.T) {
	root := t.TempDir()
	writeFeatureFile(t, root, "handler.go", "package example\n\nimport alias \"net/http\"\n\nconst RoutePattern = `POST /example`\n")
	writeFeatureFile(t, root, "core.go", `package example
type (
	Input struct {
		First, Last string
		IDs []int
	}
	Output struct { *Input }
)
func Execute() {}
func (in Input) Execute() {}
`)
	fset, files, err := ParseFeature(root, featureDir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := RoutePattern(files); err != nil || got != "POST /example" {
		t.Fatalf("RoutePattern = %q, %v", got, err)
	}
	for name, want := range map[string][]Field{
		"Input":  {{"First", "string"}, {"Last", "string"}, {"IDs", "[]int"}},
		"Output": {{Type: "*Input"}},
	} {
		if got, err := StructFields(files, name); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s fields = %+v, %v, want %+v", name, got, err, want)
		}
	}
	if got := Imports(fset, files[1]); !reflect.DeepEqual(got, []Import{{"net/http", 3}}) {
		t.Errorf("imports = %+v", got)
	}
	if got := FindFunc(files, "Execute"); got == nil || got.Recv != nil {
		t.Errorf("expected package-level Execute, got %v", got)
	}
	if FindType(files, "Output") == nil {
		t.Error("Output declaration missing")
	}
}

func TestParseFeatureSyntaxError(t *testing.T) {
	root := t.TempDir()
	writeFeatureFile(t, root, "broken.go", "package example\nfunc Broken(\n")
	if _, _, err := ParseFeature(root, featureDir); err == nil || !strings.Contains(err.Error(), "broken.go") {
		t.Fatalf("expected syntax error in broken.go, got %v", err)
	}
}

func TestRoutePatternValidation(t *testing.T) {
	for _, valid := range []string{"GET /health", "POST /api/v1/users/{id}", "DELETE /items/{id}"} {
		if !ValidRoutePatternFormat(valid) {
			t.Errorf("ValidRoutePatternFormat(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"", "/health", "TRACE /health", "GET health", "GET /a /b"} {
		if ValidRoutePatternFormat(invalid) {
			t.Errorf("ValidRoutePatternFormat(%q) = true, want false", invalid)
		}
	}

	register := NewRouteRegistry()
	if err := register("GET /api/v1/users/{id}"); err != nil {
		t.Fatalf("unexpected error registering valid route: %v", err)
	}
	if err := register("GET /api/v1/users/{other}"); err == nil {
		t.Error("expected conflict error for duplicate wildcard route")
	}
	if err := NewRouteRegistry()("GET /api/v1/{bad"); err == nil {
		t.Error("expected syntax error for malformed ServeMux wildcard")
	}
}
