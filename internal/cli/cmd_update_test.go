package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/features/update"
	"github.com/withnic/rikki/internal/shared/buildinfo"
)

type fakeUpdateClient struct {
	release    update.Release
	releaseErr error
	archive    []byte
	installed  bool
}

func (c *fakeUpdateClient) LatestRelease(context.Context) (update.Release, error) {
	return c.release, c.releaseErr
}

func (c *fakeUpdateClient) DownloadChecksums(context.Context, string) ([]byte, error) {
	name := c.release.Assets[0].Name
	return []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(c.archive), name)), nil
}

func (c *fakeUpdateClient) DownloadArchive(context.Context, string) ([]byte, error) {
	return c.archive, nil
}

func (c *fakeUpdateClient) Install(context.Context, []byte, update.Target) error {
	c.installed = true
	return nil
}

func useFakeUpdate(t *testing.T, version string, client *fakeUpdateClient) {
	t.Helper()
	previousVersion, previousClient := buildinfo.Version, newUpdateClient
	t.Cleanup(func() { buildinfo.Version, newUpdateClient = previousVersion, previousClient })
	buildinfo.Version = version
	newUpdateClient = func(string) update.Client { return client }
}

func newFakeUpdateClient() *fakeUpdateClient {
	ext := "tar.gz"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}
	archiveName := fmt.Sprintf("rikki_1.2.0_%s_%s.%s", runtime.GOOS, runtime.GOARCH, ext)
	return &fakeUpdateClient{
		release: update.Release{TagName: "v1.2.0", Assets: []update.Asset{
			{Name: archiveName, URL: "https://github.com/withnic/rikki/releases/download/v1.2.0/" + archiveName},
			{Name: update.ChecksumsName, URL: "https://github.com/withnic/rikki/releases/download/v1.2.0/checksums.txt"},
		}},
		archive: []byte("archive"),
	}
}

func TestUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		args          []string
		want          string
		wantInstalled bool
	}{
		{"up to date", "v1.2.0", []string{"update", "--check"}, "rikki v1.2.0 is up to date (latest: v1.2.0)\n", false},
		{"check", "v1.1.0", []string{"update", "--check"}, "A new version of rikki is available: v1.1.0 -> v1.2.0\nRun \"rikki update\" to update.\n", false},
		{"update", "v1.1.0", []string{"update"}, "Updated rikki from v1.1.0 to v1.2.0\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newFakeUpdateClient()
			useFakeUpdate(t, tc.version, client)
			code, stdout, stderr := runCLI(t, tc.args...)
			if code != 0 || stdout != tc.want || stderr != "" || client.installed != tc.wantInstalled {
				t.Fatalf("rikki %v = %d, stdout=%q stderr=%q installed=%v", tc.args, code, stdout, stderr, client.installed)
			}
		})
	}
}

func TestUpdateFailure(t *testing.T) {
	client := newFakeUpdateClient()
	client.releaseErr = errors.New("network down")
	useFakeUpdate(t, "v1.1.0", client)
	code, stdout, stderr := runCLI(t, "update")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "network down") {
		t.Fatalf("rikki update = %d, stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestUpdateUsage(t *testing.T) {
	client := newFakeUpdateClient()
	client.releaseErr = errors.New("must not be called")
	useFakeUpdate(t, "v1.1.0", client)
	for _, args := range [][]string{{"update", "--help"}, {"update", "-h"}} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "Usage: rikki update [--check]") {
			t.Fatalf("rikki %v = %d, stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	for _, args := range [][]string{{"update", "--bad"}, {"update", "extra"}, {"update", "--check", "extra"}} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "Usage: rikki update") || strings.Contains(stderr, "must not be called") {
			t.Fatalf("rikki %v = %d, stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}
