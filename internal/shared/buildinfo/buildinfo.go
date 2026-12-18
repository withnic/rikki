// Package buildinfo exposes the build metadata of the rikki binary.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Build metadata injected with -ldflags "-X github.com/withnic/rikki/internal/shared/buildinfo.<Name>=<value>".
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

const (
	defaultVersion = "dev"
	defaultCommit  = "none"
	defaultDate    = "unknown"
	develVersion   = "(devel)"
)

// Info is the build metadata of the running binary.
type Info struct {
	Version   string
	Commit    string
	Date      string
	GoVersion string
	OS        string
	Arch      string
}

// readBuildInfo is replaced in tests.
var readBuildInfo = debug.ReadBuildInfo

// Current returns the build metadata, falling back to the module build info
// when the values were not injected with -ldflags.
func Current() Info {
	info := Info{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	if info.Version != defaultVersion {
		return info
	}
	bi, ok := readBuildInfo()
	if !ok || bi == nil {
		return info
	}
	if v := bi.Main.Version; v != "" && v != develVersion {
		info.Version = v
	}
	for _, setting := range bi.Settings {
		switch {
		case setting.Key == "vcs.revision" && setting.Value != "" && info.Commit == defaultCommit:
			info.Commit = setting.Value
		case setting.Key == "vcs.time" && setting.Value != "" && info.Date == defaultDate:
			info.Date = setting.Value
		}
	}
	return info
}

// Format renders info as a single line.
func Format(info Info) string {
	return fmt.Sprintf("rikki %s (commit: %s, built: %s, go: %s, os/arch: %s/%s)",
		info.Version, info.Commit, info.Date, info.GoVersion, info.OS, info.Arch)
}
