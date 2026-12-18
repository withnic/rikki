package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"short help", []string{"-h"}, 0, "Usage:"},
		{"long help", []string{"--help"}, 0, "Usage:"},
		{"new help", []string{"new", "--help"}, 0, "<project_name>"},
		{"init help", []string{"init", "--help"}, 0, "Usage: rikki init [--db mode] [--module path]"},
		{"unknown", []string{"unknown"}, 2, "unknown command"},
		{"no command", nil, 2, "Usage:"},
		{"missing new name", []string{"new", "--db", "sqlite"}, 2, "missing required argument"},
		{"unexpected init arg", []string{"init", "app"}, 2, "unexpected argument"},
		{"missing add name", []string{"add"}, 2, "missing required argument"},
		{"unknown flag", []string{"bind", "--bad"}, 2, "flag provided but not defined"},
		{"unknown trailing flag", []string{"new", "app", "--bad"}, 2, "flag provided but not defined"},
		{"missing flag value", []string{"new", "app", "--db"}, 2, "flag needs an argument"},
		{"missing init flag value", []string{"init", "--db"}, 2, "flag needs an argument"},
		{"extra argument", []string{"doctor", "app"}, 2, "unexpected argument"},
		{"add outside a project", []string{"add", "example"}, 1, "rikki.json not found"},
		{"bind outside a project", []string{"bind"}, 1, "rikki.json not found"},
		{"check outside a project", []string{"check"}, 1, "rikki.json not found"},
		{"list outside a project", []string{"list"}, 1, "rikki.json not found"},
		{"doctor help", []string{"doctor", "--help"}, 0, "Usage: rikki doctor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != tc.code {
				t.Fatalf("exit code = %d, want %d; stdout=%q stderr=%q", code, tc.code, stdout.String(), stderr.String())
			}
			output := stderr.String()
			if tc.code == 0 {
				output = stdout.String()
				if stderr.Len() != 0 {
					t.Fatalf("help wrote to stderr: %q", stderr.String())
				}
			} else if stdout.Len() != 0 {
				t.Fatalf("error wrote to stdout: %q", stdout.String())
			}
			if !strings.Contains(output, tc.want) || tc.code == 2 && !strings.Contains(output, "Usage:") {
				t.Fatalf("unexpected output: %q", output)
			}
		})
	}
}
