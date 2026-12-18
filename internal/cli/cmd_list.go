package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/withnic/rikki/internal/features/list"
)

func runList(stdout, stderr io.Writer) int {
	report, err := list.List(list.ProjectReader{StartDir: "."})
	if err != nil {
		fmt.Fprintf(stderr, "rikki list: %v\n", err)
		return 1
	}
	if len(report.Features) == 0 {
		fmt.Fprintln(stdout, "No features found.")
	}
	for _, feature := range report.Features {
		fmt.Fprintln(stdout, feature.Name)
		fmt.Fprintf(stdout, "  RoutePattern: %s\n", feature.RoutePattern)
		fmt.Fprintf(stdout, "  Input: %s\n", formatFields(feature.InputFields))
		fmt.Fprintf(stdout, "  Output: %s\n", formatFields(feature.OutputFields))
	}
	return 0
}

func formatFields(fields []list.FieldInfo) string {
	if len(fields) == 0 {
		return "(empty)"
	}
	values := make([]string, 0, len(fields))
	for _, field := range fields {
		values = append(values, field.Name+" "+field.Type)
	}
	return strings.Join(values, ", ")
}
