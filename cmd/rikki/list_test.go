package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/cli"
)

func TestInitAddAndList(t *testing.T) {
	parent := t.TempDir()
	useWorkingDir(t, parent)
	runPhase3Command(t, 0, "Created", "new", "demo")
	useWorkingDir(t, filepath.Join(parent, "demo", "internal"))
	runPhase3Command(t, 0, "No features found", "list")
	runPhase3Command(t, 0, "create_user", "add", "create_user")

	core := filepath.Join("features", "create_user", "core.go")
	src, err := os.ReadFile(core)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.NewReplacer(
		"type Input struct {", "type Input struct {\n\tEmails []string",
		"type Output struct {", "type Output struct {\n\tID *int64",
	).Replace(string(src))
	if err := os.WriteFile(core, []byte(modified), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"list"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("list returned %d, stderr=%q", code, &stderr)
	}
	for _, want := range []string{"create_user\n", "RoutePattern: POST /api/v1/create_user", "Input: Emails []string, Name string", "Output: ID *int64, Name string"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("list output missing %q: %q", want, &stdout)
		}
	}
}
