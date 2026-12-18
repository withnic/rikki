package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/withnic/rikki/internal/shared/config"
)

type commandFlag struct {
	name        string
	description string
}

type command struct {
	name       string
	args       string
	summary    string
	details    string
	flags      []commandFlag
	examples   []string
	positional bool
}

var dbModes = strings.Join([]string{config.DBPostgres, config.DBSQLite, config.DBSpanner, config.DBMongo}, ", ")

var globalFlags = []commandFlag{
	{"-h, --help", "Show help"},
	{"-v, --version", "Print the version information"},
}

var commands = []command{
	{
		name: "new", args: "<project_name> [--db mode] [--module path]", positional: true,
		summary: "Create a new project in a new directory",
		details: "Create the directory <project_name> and generate rikki.json, pkg/rikki, internal/, cmd/server,\narch_test.go, AGENTS.md and go.mod for the selected database mode.",
		flags: []commandFlag{
			{"--db mode", fmt.Sprintf("Database mode: %s (default %q)", dbModes, config.DBPostgres)},
			{"--module path", "Go module path (default: <project_name>)"},
		},
		examples: []string{"rikki new my_app", "rikki new my_app --db sqlite --module example.com/my_app"},
	},
	{
		name: "init", args: "[--db mode] [--module path]",
		summary: "Initialize the current empty directory as a project",
		details: "Generate the project files in the current directory. The directory must be empty\n(only .git is allowed).",
		flags: []commandFlag{
			{"--db mode", fmt.Sprintf("Database mode: %s (default %q)", dbModes, config.DBPostgres)},
			{"--module path", "Go module path (default: the directory name)"},
		},
		examples: []string{"rikki init", "rikki init --db mongo --module example.com/my_app"},
	},
	{
		name: "add", args: "<feature_name>", positional: true,
		summary:  "Add a feature with handler.go, core.go, infra.go and feature_test.go",
		details:  "Create internal/features/<feature_name>/ with the fixed four files.\n<feature_name> must be lower snake_case and not a Go keyword.",
		examples: []string{"rikki add create_user"},
	},
	{
		name:     "bind",
		summary:  "Regenerate internal/bind_gen.go from the features",
		details:  "Parse internal/features/* and regenerate the dependency injection and HTTP routing\nin internal/bind_gen.go.",
		examples: []string{"rikki bind"},
	},
	{
		name:     "check",
		summary:  "Check the project against the architecture rules",
		details:  "Report file layout, required symbols, forbidden imports, cross-feature imports and\ngo.mod modules that violate the rules. Exits with code 1 when violations are found.",
		examples: []string{"rikki check"},
	},
	{
		name:     "list",
		summary:  "List features, routes and their Input/Output fields",
		details:  "Print each feature name, its RoutePattern and the fields of its Input and Output structs.",
		examples: []string{"rikki list"},
	},
	{
		name:     "doctor",
		summary:  "Diagnose the Go toolchain and the required tools",
		details:  "Check the Go version (1.23 or later), the tools required by the database mode and the OS.",
		examples: []string{"rikki doctor"},
	},
	{
		name:     "version",
		summary:  "Print the version information",
		details:  "Print the version, commit, build date, Go version and OS/arch of this binary.",
		examples: []string{"rikki version", "rikki --version"},
	},
	{
		name: "help", args: "[command]",
		summary:  "Show help for rikki or a command",
		details:  "Without arguments, list all commands. With a command name, show its detailed help.",
		examples: []string{"rikki help", "rikki help new"},
	},
	{
		name: "update", args: "[--check]",
		summary: "Update rikki to the latest release",
		details: "Download the latest release from GitHub Releases, verify its SHA-256 checksum and\nreplace the running binary.",
		flags: []commandFlag{
			{"--check", "Only report whether a newer release exists; do not replace the binary"},
		},
		examples: []string{"rikki update --check", "rikki update"},
	},
}

func lookupCommand(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

func (c command) syntax() string {
	if c.args == "" {
		return "rikki " + c.name
	}
	return "rikki " + c.name + " " + c.args
}

func writeCommandUsage(w io.Writer, c command) {
	fmt.Fprintf(w, "Usage: %s\n", c.syntax())
}

func writeCommandHelp(w io.Writer, c command) {
	writeCommandUsage(w, c)
	fmt.Fprintf(w, "\n%s.\n\n%s\n", c.summary, c.details)
	if len(c.flags) > 0 {
		fmt.Fprintln(w, "\nFlags:")
		writeColumns(w, c.flags)
	}
	fmt.Fprintln(w, "\nExamples:")
	for _, example := range c.examples {
		fmt.Fprintf(w, "  %s\n", example)
	}
}

func writeGlobalHelp(w io.Writer) {
	fmt.Fprint(w, "rikki scaffolds Go projects with a layered architecture and checks its rules.\n\n")
	fmt.Fprint(w, "Usage: rikki <command> [arguments]\n\nCommands:\n")
	rows := make([]commandFlag, len(commands))
	for i, c := range commands {
		rows[i] = commandFlag{c.name, c.summary}
	}
	writeColumns(w, rows)
	fmt.Fprint(w, "\nGlobal flags:\n")
	writeColumns(w, globalFlags)
	fmt.Fprint(w, "\nRun \"rikki help <command>\" for more information about a command.\n")
}

func writeColumns(w io.Writer, rows []commandFlag) {
	width := 0
	for _, row := range rows {
		width = max(width, len(row.name))
	}
	for _, row := range rows {
		fmt.Fprintf(w, "  %-*s  %s\n", width, row.name, row.description)
	}
}

// runHelp handles the arguments left after "rikki help" flags were parsed.
func runHelp(args []string, stdout, stderr io.Writer) int {
	switch len(args) {
	case 0:
		writeGlobalHelp(stdout)
		return 0
	case 1:
		if c, ok := lookupCommand(args[0]); ok {
			writeCommandHelp(stdout, c)
			return 0
		}
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
	default:
		fmt.Fprintf(stderr, "unexpected argument %q\n", args[1])
	}
	writeGlobalHelp(stderr)
	return 2
}
