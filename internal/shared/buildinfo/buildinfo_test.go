package buildinfo

import (
	"runtime"
	"runtime/debug"
	"testing"
)

func setGlobals(t *testing.T, version, commit, date string, bi *debug.BuildInfo, ok bool) {
	t.Helper()
	oldVersion, oldCommit, oldDate, oldRead := Version, Commit, Date, readBuildInfo
	t.Cleanup(func() {
		Version, Commit, Date, readBuildInfo = oldVersion, oldCommit, oldDate, oldRead
	})
	Version, Commit, Date = version, commit, date
	readBuildInfo = func() (*debug.BuildInfo, bool) { return bi, ok }
}

func vcsBuildInfo(version string) *debug.BuildInfo {
	return &debug.BuildInfo{
		Main: debug.Module{Path: "github.com/withnic/rikki", Version: version},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.time", Value: "2026-12-01T00:00:00Z"},
		},
	}
}

func TestCurrent(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		version, commit, date string
		bi                    *debug.BuildInfo
		ok                    bool
		want                  Info
	}{
		{"ldflags take precedence", "v1.0.0", "deadbee", "2026-12-02", vcsBuildInfo("v9.9.9"), true,
			Info{Version: "v1.0.0", Commit: "deadbee", Date: "2026-12-02"}},
		{"module version fallback", "dev", "none", "unknown", vcsBuildInfo("v1.2.3"), true,
			Info{Version: "v1.2.3", Commit: "abc123", Date: "2026-12-01T00:00:00Z"}},
		{"devel keeps dev", "dev", "none", "unknown", vcsBuildInfo("(devel)"), true,
			Info{Version: "dev", Commit: "abc123", Date: "2026-12-01T00:00:00Z"}},
		{"empty module version keeps dev", "dev", "none", "unknown", &debug.BuildInfo{}, true,
			Info{Version: "dev", Commit: "none", Date: "unknown"}},
		{"injected commit kept on fallback", "dev", "deadbee", "2026-12-02", vcsBuildInfo("v1.2.3"), true,
			Info{Version: "v1.2.3", Commit: "deadbee", Date: "2026-12-02"}},
		{"no build info", "dev", "none", "unknown", nil, false,
			Info{Version: "dev", Commit: "none", Date: "unknown"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setGlobals(t, tc.version, tc.commit, tc.date, tc.bi, tc.ok)
			tc.want.GoVersion, tc.want.OS, tc.want.Arch = runtime.Version(), runtime.GOOS, runtime.GOARCH
			if got := Current(); got != tc.want {
				t.Fatalf("Current() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	got := Format(Info{Version: "v1.2.3", Commit: "abc123", Date: "2026-12-01", GoVersion: "go1.23.4", OS: "linux", Arch: "amd64"})
	want := "rikki v1.2.3 (commit: abc123, built: 2026-12-01, go: go1.23.4, os/arch: linux/amd64)"
	if got != want {
		t.Fatalf("Format() = %q, want %q", got, want)
	}
}
