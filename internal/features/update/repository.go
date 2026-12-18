package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultEndpoint is the GitHub Releases API for the latest rikki release.
	DefaultEndpoint = "https://api.github.com/repos/withnic/rikki/releases/latest"

	defaultAPITimeout      = 15 * time.Second
	defaultDownloadTimeout = 60 * time.Second

	maxAPIResponse  = 2 << 20
	maxChecksums    = 1 << 20
	maxArchive      = 100 << 20
	maxBinary       = 100 << 20
	maxRedirects    = 10
	backupExtension = ".old"
)

// DefaultAllowedHosts are the GitHub hosts that serve the API and release assets.
var DefaultAllowedHosts = []string{"api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}

// Repository talks to GitHub Releases over HTTPS and replaces the running executable.
// Zero values fall back to the production defaults.
type Repository struct {
	Endpoint   string
	UserAgent  string
	HTTPClient *http.Client
	// AllowedHosts lists host names (default port 443 only) or "host:port" entries.
	AllowedHosts    []string
	APITimeout      time.Duration
	DownloadTimeout time.Duration
	// Executable returns the path of the binary to replace (default os.Executable).
	Executable func() (string, error)
	// GOOS selects the replacement strategy (default runtime.GOOS).
	GOOS string

	// Test hooks.
	maxAPIResponse, maxChecksums, maxArchive, maxBinary int64
	rename                                              func(oldpath, newpath string) error
}

// NewRepository returns a Repository with the production defaults.
func NewRepository(version string) *Repository {
	return &Repository{UserAgent: "rikki/" + version}
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// LatestRelease fetches the latest published release.
func (r *Repository) LatestRelease(ctx context.Context) (Release, error) {
	endpoint := r.Endpoint
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	body, err := r.get(ctx, endpoint, "application/vnd.github+json", or(r.APITimeout, defaultAPITimeout), or(r.maxAPIResponse, maxAPIResponse))
	if err != nil {
		return Release{}, err
	}
	var payload githubRelease
	if err := json.Unmarshal(body, &payload); err != nil {
		return Release{}, fmt.Errorf("decode release: %w", err)
	}
	if payload.Draft {
		return Release{}, fmt.Errorf("release %s is a draft", payload.TagName)
	}
	release := Release{TagName: payload.TagName, Prerelease: payload.Prerelease}
	for _, asset := range payload.Assets {
		release.Assets = append(release.Assets, Asset{Name: asset.Name, URL: asset.URL})
	}
	return release, nil
}

// DownloadChecksums downloads checksums.txt (up to 1 MiB).
func (r *Repository) DownloadChecksums(ctx context.Context, rawURL string) ([]byte, error) {
	return r.get(ctx, rawURL, "application/octet-stream", or(r.DownloadTimeout, defaultDownloadTimeout), or(r.maxChecksums, maxChecksums))
}

// DownloadArchive downloads a release archive (up to 100 MiB).
func (r *Repository) DownloadArchive(ctx context.Context, rawURL string) ([]byte, error) {
	return r.get(ctx, rawURL, "application/octet-stream", or(r.DownloadTimeout, defaultDownloadTimeout), or(r.maxArchive, maxArchive))
}

// Install extracts the binary from archive and replaces the running executable.
func (r *Repository) Install(ctx context.Context, archive []byte, target Target) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	binary, err := extractBinary(archive, target, or(r.maxBinary, maxBinary))
	if err != nil {
		return err
	}
	executable := r.Executable
	if executable == nil {
		executable = os.Executable
	}
	exe, err := executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.replace(exe, binary)
}

func or[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}

func (r *Repository) checkURL(u *url.URL) error {
	if u.Scheme != "https" {
		return fmt.Errorf("refusing non-HTTPS URL %q", u.Redacted())
	}
	allowed := r.AllowedHosts
	if allowed == nil {
		allowed = DefaultAllowedHosts
	}
	port := u.Port()
	for _, host := range allowed {
		if strings.Contains(host, ":") && u.Host == host ||
			!strings.Contains(host, ":") && u.Hostname() == host && (port == "" || port == "443") {
			return nil
		}
	}
	return fmt.Errorf("refusing host %q that is not allowed", u.Host)
}

func (r *Repository) client() *http.Client {
	var c http.Client
	if r.HTTPClient != nil {
		c = *r.HTTPClient
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}
		return r.checkURL(req.URL)
	}
	return &c
}

func (r *Repository) get(ctx context.Context, rawURL, accept string, timeout time.Duration, limit int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if err := r.checkURL(u); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", or(r.UserAgent, "rikki"))
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: unexpected status %s", u.Redacted(), resp.Status)
	}
	return readLimited(resp.Body, limit, u.Redacted())
}

func readLimited(reader io.Reader, limit int64, name string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds the size limit of %d bytes", name, limit)
	}
	return data, nil
}

// checkEntryName rejects absolute paths and parent directory references.
func checkEntryName(name string) error {
	slashed := strings.ReplaceAll(name, `\`, "/")
	if name == "" || path.IsAbs(slashed) || len(slashed) >= 2 && slashed[1] == ':' {
		return fmt.Errorf("archive entry %q has an unsafe path", name)
	}
	for _, element := range strings.Split(slashed, "/") {
		if element == ".." {
			return fmt.Errorf("archive entry %q has an unsafe path", name)
		}
	}
	return nil
}

func extractBinary(archive []byte, target Target, limit int64) ([]byte, error) {
	var (
		found  []byte
		count  int
		accept = func(name string, mode fs.FileMode, size int64, open func() (io.Reader, func() error, error)) error {
			if err := checkEntryName(name); err != nil {
				return err
			}
			switch {
			case mode.IsDir():
				return nil
			case !mode.IsRegular():
				return fmt.Errorf("archive entry %q is not a regular file", name)
			case path.Base(strings.ReplaceAll(name, `\`, "/")) != target.BinaryName:
				return nil
			case size > limit:
				return fmt.Errorf("archive entry %q exceeds the size limit of %d bytes", name, limit)
			}
			reader, closeFn, err := open()
			if err != nil {
				return err
			}
			data, err := readLimited(reader, limit, name)
			if closeErr := closeFn(); err == nil {
				err = closeErr
			}
			if err != nil {
				return err
			}
			found = data
			count++
			return nil
		}
	)
	var err error
	switch target.Format {
	case FormatTarGz:
		err = walkTarGz(archive, accept)
	case FormatZip:
		err = walkZip(archive, accept)
	default:
		err = fmt.Errorf("unsupported archive format %q", target.Format)
	}
	switch {
	case err != nil:
		return nil, err
	case count == 0:
		return nil, fmt.Errorf("archive has no %q", target.BinaryName)
	case count > 1:
		return nil, fmt.Errorf("archive has more than one %q", target.BinaryName)
	}
	return found, nil
}

type entryFunc func(name string, mode fs.FileMode, size int64, open func() (io.Reader, func() error, error)) error

func walkTarGz(archive []byte, accept entryFunc) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("open tar.gz: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar.gz: %w", err)
		}
		if header.Typeflag == tar.TypeLink {
			return fmt.Errorf("archive entry %q is not a regular file", header.Name)
		}
		open := func() (io.Reader, func() error, error) { return tr, func() error { return nil }, nil }
		if err := accept(header.Name, header.FileInfo().Mode(), header.Size, open); err != nil {
			return err
		}
	}
}

func walkZip(archive []byte, accept entryFunc) error {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	for _, file := range zr.File {
		size := int64(min(file.UncompressedSize64, math.MaxInt64))
		open := func() (io.Reader, func() error, error) {
			rc, err := file.Open()
			if err != nil {
				return nil, nil, err
			}
			return rc, rc.Close, nil
		}
		if err := accept(file.Name, file.Mode(), size, open); err != nil {
			return err
		}
	}
	return nil
}

// replace writes binary next to exe and swaps it in. On failure exe is left unchanged.
func (r *Repository) replace(exe string, binary []byte) (err error) {
	mode := fs.FileMode(0o755)
	if info, statErr := os.Stat(exe); statErr == nil && info.Mode().Perm()&0o111 != 0 {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), "."+filepath.Base(exe)+".new-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(binary); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmpName, mode)
	}
	if err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	rename := r.rename
	if rename == nil {
		rename = os.Rename
	}
	if or(r.GOOS, runtime.GOOS) != "windows" {
		if err = rename(tmpName, exe); err != nil {
			return fmt.Errorf("replace executable: %w", err)
		}
		return nil
	}
	return replaceWithBackup(tmpName, exe, rename)
}

// replaceWithBackup moves exe to exe.old, moves tmp to exe and restores exe.old when that fails.
// It is used on Windows, where a running executable can be renamed but not overwritten.
func replaceWithBackup(tmp, exe string, rename func(oldpath, newpath string) error) error {
	backup := exe + backupExtension
	if err := os.Remove(backup); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove stale backup: %w", err)
	}
	if err := rename(exe, backup); err != nil {
		return fmt.Errorf("back up executable: %w", err)
	}
	if err := rename(tmp, exe); err != nil {
		if restoreErr := rename(backup, exe); restoreErr != nil {
			return fmt.Errorf("replace executable: %w (restore from %s failed: %v)", err, backup, restoreErr)
		}
		return fmt.Errorf("replace executable: %w", err)
	}
	// The running executable cannot be deleted on Windows; a later update removes it.
	_ = os.Remove(backup)
	return nil
}
