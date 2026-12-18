package cli

import (
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/shared/buildinfo"
)

func runVersion(stdout io.Writer) int {
	fmt.Fprintln(stdout, buildinfo.Format(buildinfo.Current()))
	return 0
}
