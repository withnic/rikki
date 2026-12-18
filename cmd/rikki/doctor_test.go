package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/cli"
)

func TestDoctorOutsideProjectWithMissingTools(t *testing.T) {
	useWorkingDir(t, t.TempDir())
	t.Setenv("PATH", "")

	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"doctor"}, &stdout, &stderr); code != 1 || stderr.Len() != 0 {
		t.Fatalf("doctor returned %d, stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	for _, want := range []string{
		"OS/Arch: " + runtime.GOOS + "/" + runtime.GOARCH,
		"DB mode: postgres", "[WARN] rikki.json: rikki.json not found", "[FAIL] go:", "[FAIL] sqlc:",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("doctor output missing %q: %q", want, &stdout)
		}
	}
}
