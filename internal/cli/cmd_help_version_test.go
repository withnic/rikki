package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/shared/buildinfo"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	want := buildinfo.Format(buildinfo.Current()) + "\n"
	if !strings.HasPrefix(want, "rikki ") || !strings.Contains(want, "(commit: ") || !strings.Contains(want, ", os/arch: ") {
		t.Fatalf("unexpected version format: %q", want)
	}
	for _, arg := range []string{"version", "--version", "-v"} {
		code, stdout, stderr := runCLI(t, arg)
		if code != 0 || stdout != want || stderr != "" {
			t.Fatalf("rikki %s = %d, stdout=%q stderr=%q, want 0 and %q", arg, code, stdout, stderr, want)
		}
	}
}

func TestVersionErrors(t *testing.T) {
	for _, args := range [][]string{
		{"version", "extra"},
		{"--version", "extra"},
		{"-v", "extra"},
		{"version", "--bad"},
	} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "Usage: rikki version") {
			t.Fatalf("rikki %v = %d, stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestGlobalHelp(t *testing.T) {
	var outputs []string
	for _, arg := range []string{"help", "--help", "-h"} {
		code, stdout, stderr := runCLI(t, arg)
		if code != 0 || stderr != "" {
			t.Fatalf("rikki %s = %d, stderr=%q", arg, code, stderr)
		}
		outputs = append(outputs, stdout)
	}
	if outputs[0] != outputs[1] || outputs[0] != outputs[2] {
		t.Fatalf("global help outputs differ: %q", outputs)
	}
	for _, want := range []string{"Usage: rikki <command>", "-h, --help", "-v, --version",
		"\n  new ", "\n  init ", "\n  add ", "\n  bind ", "\n  check ", "\n  list ", "\n  doctor ", "\n  version ", "\n  help ", "\n  update "} {
		if !strings.Contains(outputs[0], want) {
			t.Errorf("global help missing %q:\n%s", want, outputs[0])
		}
	}
}

func TestCommandHelp(t *testing.T) {
	names := []string{"new", "init", "add", "bind", "check", "list", "doctor", "version", "help", "update"}
	if len(commands) != len(names) {
		t.Fatalf("commands has %d entries, want %d", len(commands), len(names))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			code, want, stderr := runCLI(t, "help", name)
			if code != 0 || stderr != "" {
				t.Fatalf("rikki help %s = %d, stderr=%q", name, code, stderr)
			}
			for _, part := range []string{"Usage: rikki " + name, "Examples:\n  rikki "} {
				if !strings.Contains(want, part) {
					t.Fatalf("help for %s missing %q:\n%s", name, part, want)
				}
			}
			for _, flag := range []string{"--help", "-h"} {
				code, stdout, stderr := runCLI(t, name, flag)
				if code != 0 || stdout != want || stderr != "" {
					t.Fatalf("rikki %s %s = %d, stdout=%q stderr=%q, want %q", name, flag, code, stdout, stderr, want)
				}
			}
		})
	}
}

func TestCommandHelpFlags(t *testing.T) {
	for name, want := range map[string]string{
		"new":    `--db mode`,
		"init":   `(default "postgres")`,
		"update": "--check",
	} {
		if _, stdout, _ := runCLI(t, "help", name); !strings.Contains(stdout, "Flags:") || !strings.Contains(stdout, want) {
			t.Fatalf("help for %s missing flags %q:\n%s", name, want, stdout)
		}
	}
}

func TestHelpErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"help", "unknown"}, `unknown command "unknown"`},
		{[]string{"help", "new", "extra"}, `unexpected argument "extra"`},
		{[]string{"--help", "unknown"}, `unknown command "unknown"`},
		{[]string{"help", "--bad"}, "flag provided but not defined"},
		{nil, "Usage: rikki <command>"},
		{[]string{"unknown"}, "Usage: rikki <command>"},
	} {
		code, stdout, stderr := runCLI(t, tc.args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, tc.want) || !strings.Contains(stderr, "Usage:") {
			t.Fatalf("rikki %v = %d, stdout=%q stderr=%q, want %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}
