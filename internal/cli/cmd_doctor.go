package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/features/doctor"
)

func runDoctor(stdout io.Writer) int {
	report := doctor.Diagnose(context.Background(), doctor.Repository{StartDir: "."})
	fmt.Fprintf(stdout, "OS/Arch: %s/%s\n", report.OS, report.Arch)
	if report.DBMode != "" {
		fmt.Fprintf(stdout, "DB mode: %s\n", report.DBMode)
	}
	for _, item := range report.Items {
		fmt.Fprintf(stdout, "[%s] %s: %s\n", item.Status, item.Name, item.Detail)
		if item.Hint != "" {
			fmt.Fprintf(stdout, "  %s\n", item.Hint)
		}
	}
	if report.HasFailure() {
		return 1
	}
	return 0
}
