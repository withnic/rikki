package cli

import (
	"context"
	"fmt"
	"io"
	"runtime"

	"github.com/withnic/rikki/internal/features/update"
	"github.com/withnic/rikki/internal/shared/buildinfo"
)

// newUpdateClient is replaced in tests to avoid network access.
var newUpdateClient = func(version string) update.Client { return update.NewRepository(version) }

func runUpdate(checkOnly bool, stdout, stderr io.Writer) int {
	version := buildinfo.Current().Version
	result, err := update.Run(context.Background(), update.Options{
		CheckOnly:      checkOnly,
		CurrentVersion: version,
		GOOS:           runtime.GOOS,
		GOARCH:         runtime.GOARCH,
	}, newUpdateClient(version))
	if err != nil {
		fmt.Fprintf(stderr, "rikki update: %v\n", err)
		return 1
	}
	switch {
	case !result.UpdateAvailable:
		fmt.Fprintf(stdout, "rikki %s is up to date (latest: %s)\n", result.CurrentVersion, result.LatestVersion)
	case !result.Updated:
		fmt.Fprintf(stdout, "A new version of rikki is available: %s -> %s\nRun \"rikki update\" to update.\n", result.CurrentVersion, result.LatestVersion)
	default:
		fmt.Fprintf(stdout, "Updated rikki from %s to %s\n", result.CurrentVersion, result.LatestVersion)
	}
	return 0
}
