package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	semverPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)` +
		`(?:-((?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?` +
		`(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	platformPattern = regexp.MustCompile(`^[a-z0-9]+$`)
)

// ParseVersion parses "vX.Y.Z" or "X.Y.Z" with an optional prerelease and build metadata.
func ParseVersion(s string) (Version, error) {
	match := semverPattern.FindStringSubmatch(s)
	if match == nil {
		return Version{}, fmt.Errorf("invalid semantic version %q", s)
	}
	var numbers [3]uint64
	for i := range numbers {
		n, err := strconv.ParseUint(match[i+1], 10, 64)
		if err != nil {
			return Version{}, fmt.Errorf("invalid semantic version %q: %w", s, err)
		}
		numbers[i] = n
	}
	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Prerelease: match[4]}, nil
}

// String renders v without the "v" prefix.
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Prerelease != "" {
		s += "-" + v.Prerelease
	}
	return s
}

// Compare returns -1, 0 or 1 following the SemVer 2.0.0 precedence rules.
func Compare(a, b Version) int {
	for _, pair := range [][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if pair[0] != pair[1] {
			if pair[0] < pair[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case a.Prerelease == b.Prerelease:
		return 0
	case a.Prerelease == "":
		return 1
	case b.Prerelease == "":
		return -1
	}
	left, right := strings.Split(a.Prerelease, "."), strings.Split(b.Prerelease, ".")
	for i := 0; i < len(left) && i < len(right); i++ {
		if c := compareIdentifier(left[i], right[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(left) < len(right):
		return -1
	case len(left) > len(right):
		return 1
	}
	return 0
}

func compareIdentifier(a, b string) int {
	an, aErr := strconv.ParseUint(a, 10, 64)
	bn, bErr := strconv.ParseUint(b, 10, 64)
	switch {
	case aErr == nil && bErr == nil:
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// IsNewer reports whether latest should replace current. A current version that is
// not a semantic version (such as "dev" or "(devel)") is a development build and is
// always older than a release.
func IsNewer(current string, latest Version) bool {
	cur, err := ParseVersion(current)
	if err != nil {
		return true
	}
	return Compare(cur, latest) < 0
}

// ResolveTarget returns the GoReleaser archive name and the binary name for a platform.
func ResolveTarget(latest Version, goos, goarch string) (Target, error) {
	if !platformPattern.MatchString(goos) || !platformPattern.MatchString(goarch) {
		return Target{}, fmt.Errorf("invalid platform %q/%q", goos, goarch)
	}
	target := Target{Format: FormatTarGz, BinaryName: "rikki"}
	if goos == "windows" {
		target = Target{Format: FormatZip, BinaryName: "rikki.exe"}
	}
	target.ArchiveName = fmt.Sprintf("rikki_%s_%s_%s.%s", latest, goos, goarch, target.Format)
	return target, nil
}

// ParseChecksums parses a sha256sum style file ("<hex>  <name>" per line).
func ParseChecksums(data []byte) (map[string][sha256.Size]byte, error) {
	sums := make(map[string][sha256.Size]byte)
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		digest, name, ok := strings.Cut(line, " ")
		name = strings.TrimPrefix(strings.TrimLeft(name, " "), "*")
		decoded, err := hex.DecodeString(digest)
		if !ok || name == "" || err != nil || len(decoded) != sha256.Size {
			return nil, fmt.Errorf("checksums.txt line %d is malformed", i+1)
		}
		var sum [sha256.Size]byte
		copy(sum[:], decoded)
		if previous, exists := sums[name]; exists && previous != sum {
			return nil, fmt.Errorf("checksums.txt has conflicting entries for %q", name)
		}
		sums[name] = sum
	}
	return sums, nil
}

// VerifySHA256 checks data against the entry for name in sums.
func VerifySHA256(sums map[string][sha256.Size]byte, name string, data []byte) error {
	want, ok := sums[name]
	if !ok {
		return fmt.Errorf("checksums.txt has no entry for %q", name)
	}
	got := sha256.Sum256(data)
	if !bytes.Equal(got[:], want[:]) {
		return fmt.Errorf("SHA-256 mismatch for %q: got %x, want %x", name, got, want)
	}
	return nil
}

func findAsset(release Release, name string) (string, error) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			if asset.URL == "" {
				break
			}
			return asset.URL, nil
		}
	}
	return "", fmt.Errorf("release %s has no asset %q", release.TagName, name)
}

// Run checks the latest release and, unless opts.CheckOnly, installs it after verifying its checksum.
func Run(ctx context.Context, opts Options, client Client) (Result, error) {
	result := Result{CurrentVersion: opts.CurrentVersion}
	if client == nil {
		return result, errors.New("update client is not configured")
	}
	release, err := client.LatestRelease(ctx)
	if err != nil {
		return result, fmt.Errorf("fetch latest release: %w", err)
	}
	latest, err := ParseVersion(release.TagName)
	if err != nil {
		return result, fmt.Errorf("latest release: %w", err)
	}
	if release.Prerelease || latest.Prerelease != "" {
		return result, fmt.Errorf("latest release %s is not a stable release", release.TagName)
	}
	result.LatestVersion = release.TagName
	result.UpdateAvailable = IsNewer(opts.CurrentVersion, latest)
	if !result.UpdateAvailable || opts.CheckOnly {
		return result, nil
	}

	target, err := ResolveTarget(latest, opts.GOOS, opts.GOARCH)
	if err != nil {
		return result, err
	}
	archiveURL, err := findAsset(release, target.ArchiveName)
	if err != nil {
		return result, err
	}
	checksumsURL, err := findAsset(release, ChecksumsName)
	if err != nil {
		return result, err
	}
	checksums, err := client.DownloadChecksums(ctx, checksumsURL)
	if err != nil {
		return result, fmt.Errorf("download %s: %w", ChecksumsName, err)
	}
	sums, err := ParseChecksums(checksums)
	if err != nil {
		return result, err
	}
	if _, ok := sums[target.ArchiveName]; !ok {
		return result, fmt.Errorf("checksums.txt has no entry for %q", target.ArchiveName)
	}
	archive, err := client.DownloadArchive(ctx, archiveURL)
	if err != nil {
		return result, fmt.Errorf("download %s: %w", target.ArchiveName, err)
	}
	if err := VerifySHA256(sums, target.ArchiveName, archive); err != nil {
		return result, err
	}
	if err := client.Install(ctx, archive, target); err != nil {
		return result, fmt.Errorf("install %s: %w", release.TagName, err)
	}
	result.Updated = true
	return result, nil
}
