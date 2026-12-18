package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Version
	}{
		{"v1.2.3", Version{Major: 1, Minor: 2, Patch: 3}},
		{"1.2.3", Version{Major: 1, Minor: 2, Patch: 3}},
		{"v0.1.0-rc.1+build.5", Version{Minor: 1, Prerelease: "rc.1"}},
		{"v0.0.0-20261202010203-abcdef123456", Version{Prerelease: "20261202010203-abcdef123456"}},
	} {
		if got, err := ParseVersion(tc.in); err != nil || got != tc.want {
			t.Errorf("ParseVersion(%q) = %+v, %v; want %+v", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "dev", "(devel)", "v1.2", "v01.2.3", "1.2.3-", "1.2.3-01", "vv1.2.3", "1.2.3 ", "latest"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("ParseVersion(%q) succeeded", bad)
		}
	}
}

func TestCompare(t *testing.T) {
	ordered := []string{"0.9.9", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0"}
	for i := range ordered {
		for j := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(mustVersion(t, ordered[i]), mustVersion(t, ordered[j])); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	if Compare(mustVersion(t, "v1.2.3"), mustVersion(t, "1.2.3+meta")) != 0 {
		t.Error("prefix and build metadata must not affect precedence")
	}
}

func TestIsNewer(t *testing.T) {
	latest := mustVersion(t, "v1.2.0")
	for _, tc := range []struct {
		current string
		want    bool
	}{
		{"v1.2.0", false}, // same
		{"1.2.0", false},  // same without v
		{"v1.3.0", false}, // newer than latest
		{"v1.1.9", true},  // minor update
		{"v0.9.0", true},  // major update
		{"v1.2.0-rc.1", true},
		{"dev", true},
		{"(devel)", true},
		{"garbage", true},
	} {
		if got := IsNewer(tc.current, latest); got != tc.want {
			t.Errorf("IsNewer(%q, v1.2.0) = %v, want %v", tc.current, got, tc.want)
		}
	}
}

func TestResolveTarget(t *testing.T) {
	v := mustVersion(t, "v1.2.3")
	for _, tc := range []struct {
		goos, goarch string
		want         Target
	}{
		{"linux", "amd64", Target{"rikki_1.2.3_linux_amd64.tar.gz", FormatTarGz, "rikki"}},
		{"darwin", "arm64", Target{"rikki_1.2.3_darwin_arm64.tar.gz", FormatTarGz, "rikki"}},
		{"windows", "amd64", Target{"rikki_1.2.3_windows_amd64.zip", FormatZip, "rikki.exe"}},
	} {
		if got, err := ResolveTarget(v, tc.goos, tc.goarch); err != nil || got != tc.want {
			t.Errorf("ResolveTarget(%s/%s) = %+v, %v; want %+v", tc.goos, tc.goarch, got, err, tc.want)
		}
	}
	if _, err := ResolveTarget(v, "../linux", "amd64"); err == nil {
		t.Error("ResolveTarget accepted an unsafe GOOS")
	}
}

func checksumLine(name string, data []byte) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
}

func TestChecksums(t *testing.T) {
	data := []byte("archive")
	sums, err := ParseChecksums([]byte(checksumLine("a.tar.gz", data) + "\r\n" + fmt.Sprintf("%x *b.zip\r\n", sha256.Sum256([]byte("b")))))
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 2 {
		t.Fatalf("parsed %d entries, want 2", len(sums))
	}
	if err := VerifySHA256(sums, "a.tar.gz", data); err != nil {
		t.Errorf("matching digest: %v", err)
	}
	if err := VerifySHA256(sums, "b.zip", []byte("b")); err != nil {
		t.Errorf("binary-mode entry: %v", err)
	}
	if err := VerifySHA256(sums, "a.tar.gz", []byte("tampered")); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Errorf("mismatch error = %v", err)
	}
	if err := VerifySHA256(sums, "missing.zip", data); err == nil || !strings.Contains(err.Error(), "no entry") {
		t.Errorf("missing entry error = %v", err)
	}
	for _, bad := range []string{"nothex  a\n", "abcd  a\n", checksumLine("", data), strings.Repeat("0", 64) + "\n",
		checksumLine("a", data) + checksumLine("a", []byte("other"))} {
		if _, err := ParseChecksums([]byte(bad)); err == nil {
			t.Errorf("ParseChecksums(%q) succeeded", bad)
		}
	}
}

type fakeClient struct {
	release            Release
	releaseErr         error
	checksums, archive []byte
	calls              []string
	installed          *Target
}

func (c *fakeClient) LatestRelease(context.Context) (Release, error) {
	c.calls = append(c.calls, "release")
	return c.release, c.releaseErr
}

func (c *fakeClient) DownloadChecksums(_ context.Context, url string) ([]byte, error) {
	c.calls = append(c.calls, "checksums:"+url)
	return c.checksums, nil
}

func (c *fakeClient) DownloadArchive(_ context.Context, url string) ([]byte, error) {
	c.calls = append(c.calls, "archive:"+url)
	return c.archive, nil
}

func (c *fakeClient) Install(_ context.Context, archive []byte, target Target) error {
	c.calls = append(c.calls, "install")
	c.installed = &target
	return nil
}

func newFakeClient() *fakeClient {
	archive := []byte("linux archive")
	return &fakeClient{
		release: Release{TagName: "v1.2.0", Assets: []Asset{
			{Name: "rikki_1.2.0_linux_amd64.tar.gz", URL: "https://example.test/archive"},
			{Name: ChecksumsName, URL: "https://example.test/checksums"},
		}},
		checksums: []byte(checksumLine("rikki_1.2.0_linux_amd64.tar.gz", archive)),
		archive:   archive,
	}
}

func TestRun(t *testing.T) {
	linux := Options{GOOS: "linux", GOARCH: "amd64"}
	for _, tc := range []struct {
		name      string
		opts      Options
		mutate    func(*fakeClient)
		want      Result
		wantErr   string
		wantCalls []string
	}{
		{name: "up to date", opts: Options{CurrentVersion: "v1.2.0"},
			want: Result{CurrentVersion: "v1.2.0", LatestVersion: "v1.2.0"}, wantCalls: []string{"release"}},
		{name: "check only", opts: Options{CheckOnly: true, CurrentVersion: "v1.1.0"},
			want: Result{CurrentVersion: "v1.1.0", LatestVersion: "v1.2.0", UpdateAvailable: true}, wantCalls: []string{"release"}},
		{name: "update", opts: Options{CurrentVersion: "dev"},
			want:      Result{CurrentVersion: "dev", LatestVersion: "v1.2.0", UpdateAvailable: true, Updated: true},
			wantCalls: []string{"release", "checksums:https://example.test/checksums", "archive:https://example.test/archive", "install"}},
		{name: "checksum mismatch", opts: Options{CurrentVersion: "v1.0.0"},
			mutate:    func(c *fakeClient) { c.archive = []byte("tampered") },
			wantErr:   "SHA-256 mismatch",
			wantCalls: []string{"release", "checksums:https://example.test/checksums", "archive:https://example.test/archive"}},
		{name: "checksum entry missing", opts: Options{CurrentVersion: "v1.0.0"},
			mutate:    func(c *fakeClient) { c.checksums = []byte(checksumLine("other.tar.gz", c.archive)) },
			wantErr:   "no entry",
			wantCalls: []string{"release", "checksums:https://example.test/checksums"}},
		{name: "asset missing", opts: Options{CurrentVersion: "v1.0.0", GOOS: "plan9", GOARCH: "amd64"},
			wantErr: "no asset", wantCalls: []string{"release"}},
		{name: "invalid tag", opts: Options{CurrentVersion: "v1.0.0"},
			mutate:  func(c *fakeClient) { c.release.TagName = "nightly" },
			wantErr: "invalid semantic version", wantCalls: []string{"release"}},
		{name: "prerelease", opts: Options{CurrentVersion: "v1.0.0"},
			mutate:  func(c *fakeClient) { c.release.TagName = "v1.3.0-rc.1" },
			wantErr: "not a stable release", wantCalls: []string{"release"}},
		{name: "release error", opts: Options{CurrentVersion: "v1.0.0"},
			mutate:  func(c *fakeClient) { c.releaseErr = errors.New("offline") },
			wantErr: "offline", wantCalls: []string{"release"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newFakeClient()
			if tc.mutate != nil {
				tc.mutate(client)
			}
			opts := tc.opts
			if opts.GOOS == "" {
				opts.GOOS, opts.GOARCH = linux.GOOS, linux.GOARCH
			}
			got, err := Run(context.Background(), opts, client)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Run error = %v, want %q", err, tc.wantErr)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("Run = %+v, %v; want %+v", got, err, tc.want)
			}
			if strings.Join(client.calls, ",") != strings.Join(tc.wantCalls, ",") {
				t.Fatalf("calls = %q, want %q", client.calls, tc.wantCalls)
			}
			if tc.name == "update" && (client.installed == nil || client.installed.BinaryName != "rikki") {
				t.Fatalf("installed target = %+v", client.installed)
			}
		})
	}
}
