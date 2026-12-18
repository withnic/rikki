package cli

import (
	"fmt"
	"io"

	"github.com/withnic/rikki/internal/features/scaffold"
)

func runAdd(name string, stdout, stderr io.Writer) int {
	store, err := scaffold.OpenProject(".")
	if err == nil {
		err = scaffold.Add(scaffold.AddInput{FeatureName: name}, store)
	}
	if err != nil {
		fmt.Fprintf(stderr, "rikki add: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Added feature %s\n", name)
	return 0
}
