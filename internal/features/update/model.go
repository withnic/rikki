// Package update checks GitHub Releases for a newer rikki and replaces the running binary.
package update

import "context"

// Archive formats produced by GoReleaser.
const (
	FormatTarGz = "tar.gz"
	FormatZip   = "zip"
)

// ChecksumsName is the GoReleaser checksum file name.
const ChecksumsName = "checksums.txt"

// Asset is a file attached to a release.
type Asset struct {
	Name string
	URL  string
}

// Release is a published release.
type Release struct {
	TagName    string
	Prerelease bool
	Assets     []Asset
}

// Options controls Run.
type Options struct {
	CheckOnly      bool
	CurrentVersion string
	GOOS           string
	GOARCH         string
}

// Result reports what Run did.
type Result struct {
	CurrentVersion  string
	LatestVersion   string
	Updated         bool
	UpdateAvailable bool
}

// Target is the archive to download and the binary to extract from it.
type Target struct {
	ArchiveName string
	Format      string
	BinaryName  string
}

// Version is a parsed semantic version. Build metadata is ignored.
type Version struct {
	Major, Minor, Patch uint64
	Prerelease          string
}

// Client fetches releases, downloads assets and installs the new binary.
type Client interface {
	LatestRelease(ctx context.Context) (Release, error)
	DownloadChecksums(ctx context.Context, url string) ([]byte, error)
	DownloadArchive(ctx context.Context, url string) ([]byte, error)
	// Install extracts target.BinaryName from the verified archive and replaces the running binary.
	Install(ctx context.Context, archive []byte, target Target) error
}
