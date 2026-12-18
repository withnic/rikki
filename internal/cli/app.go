package cli

import (
	"flag"
	"fmt"
	"io"
)

// Run handles CLI arguments and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeGlobalHelp(stderr)
		return 2
	}

	name := args[0]
	switch name {
	case "-h", "--help":
		name = "help"
	case "-v", "--version":
		name = "version"
	}
	cmd, ok := lookupCommand(name)
	if !ok {
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		writeGlobalHelp(stderr)
		return 2
	}

	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var options initOptions
	var updateCheck bool
	switch name {
	case "new", "init":
		options.register(flags)
	case "update":
		flags.BoolVar(&updateCheck, "check", false, "only check for a newer release")
	}
	parse := func(args []string) (int, bool) {
		switch err := flags.Parse(args); err {
		case nil:
			return 0, true
		case flag.ErrHelp:
			writeCommandHelp(stdout, cmd)
			return 0, false
		default:
			fmt.Fprintln(stderr, err)
			writeCommandUsage(stderr, cmd)
			return 2, false
		}
	}

	if code, ok := parse(args[1:]); !ok {
		return code
	}
	remaining := flags.Args()
	if name == "help" {
		return runHelp(remaining, stdout, stderr)
	}
	var arg string
	if cmd.positional {
		if len(remaining) == 0 || remaining[0] == "" {
			fmt.Fprintln(stderr, "missing required argument")
			writeCommandUsage(stderr, cmd)
			return 2
		}
		arg = remaining[0]
		remaining = remaining[1:]
		if name == "new" && len(remaining) > 0 {
			if code, ok := parse(remaining); !ok {
				return code
			}
			remaining = flags.Args()
		}
	}
	if len(remaining) != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", remaining[0])
		writeCommandUsage(stderr, cmd)
		return 2
	}
	switch name {
	case "new":
		return runNew(arg, options, flags, stdout, stderr)
	case "init":
		return runInit(options, flags, stdout, stderr)
	case "add":
		return runAdd(arg, stdout, stderr)
	case "bind":
		return runBind(stdout, stderr)
	case "check":
		return runCheck(stdout, stderr)
	case "list":
		return runList(stdout, stderr)
	case "doctor":
		return runDoctor(stdout)
	case "version":
		return runVersion(stdout)
	case "update":
		return runUpdate(updateCheck, stdout, stderr)
	}
	fmt.Fprintf(stderr, "rikki %s: not implemented\n", name)
	return 1
}
