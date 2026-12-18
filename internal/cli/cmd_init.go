package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/features/scaffold"
	"github.com/withnic/rikki/internal/shared/config"
)

type initOptions struct {
	dbMode string
	module string
}

func (o *initOptions) register(flags *flag.FlagSet) {
	flags.StringVar(&o.dbMode, "db", config.DBPostgres, "database mode")
	flags.StringVar(&o.module, "module", "", "Go module path")
}

func checkEmptyFlag(flags *flag.FlagSet) string {
	var emptyFlag string
	flags.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			emptyFlag = f.Name
		}
	})
	return emptyFlag
}

func runNew(name string, options initOptions, flags *flag.FlagSet, stdout, stderr io.Writer) int {
	if emptyFlag := checkEmptyFlag(flags); emptyFlag != "" {
		fmt.Fprintf(stderr, "rikki new: --%s requires a non-empty value\n", emptyFlag)
		return 1
	}

	result, err := scaffold.New(scaffold.InitInput{
		ProjectName: name,
		Module:      options.module,
		DBMode:      options.dbMode,
	}, scaffold.FileStore{ParentDir: "."})
	if err != nil {
		fmt.Fprintf(stderr, "rikki new: %v\n", err)
		return 1
	}
	for _, warning := range result.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	fmt.Fprintf(stdout, "Created %s\n", result.ProjectName)
	return 0
}

func runInit(options initOptions, flags *flag.FlagSet, stdout, stderr io.Writer) int {
	if emptyFlag := checkEmptyFlag(flags); emptyFlag != "" {
		fmt.Fprintf(stderr, "rikki init: --%s requires a non-empty value\n", emptyFlag)
		return 1
	}

	result, err := scaffold.Init(scaffold.InitInput{
		Module: options.module,
		DBMode: options.dbMode,
	}, scaffold.FileStore{ParentDir: "."})
	if err != nil {
		fmt.Fprintf(stderr, "rikki init: %v\n", err)
		return 1
	}
	for _, warning := range result.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	fmt.Fprintf(stdout, "Initialized %s\n", result.ProjectName)
	return 0
}
