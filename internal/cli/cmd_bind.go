package cli

import (
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/features/bind"
)

func runBind(stdout, stderr io.Writer) int {
	store, err := bind.OpenBindProject(".")
	var result bind.BindResult
	if err == nil {
		result, err = bind.Bind(store, bind.NewRouteRegistry())
	}
	if err != nil {
		fmt.Fprintf(stderr, "rikki bind: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Bound %d features in %s\n", result.FeatureCount, bind.OutputPath)
	return 0
}
