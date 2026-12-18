package cli

import (
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/features/check"
)

func runCheck(stdout, stderr io.Writer) int {
	project, err := check.ReadProject(".")
	if err != nil {
		fmt.Fprintf(stderr, "rikki check: %v\n", err)
		return 1
	}
	report := check.Check(project)
	if len(report.Violations) == 0 {
		fmt.Fprintln(stdout, "Architecture check passed.")
		return 0
	}
	for _, v := range report.Violations {
		fmt.Fprintln(stderr, v)
	}
	return 1
}
