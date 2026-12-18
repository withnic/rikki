package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	oldBinary = "old binary"
	newBinary = "new binary"
)

type entry struct {
	name, body string
	symlink    bool
}

func tarGz(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		header := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.symlink {
			header = &tar.Header{Name: e.name, Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: e.body}
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if !e.symlink {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipArchive(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		header.SetMode(0o755)
		if e.symlink {
			header.SetMode(fs.ModeSymlink | 0o777)
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fixture is an offline GitHub Releases server and an executable to replace.
type fixture struct {
	server      *httptest.Server
	repo        *Repository
	exe         string
	opts        Options
	archiveName string
	files       map[string][]byte
	// archiveURL overrides the archive download URL in the release JSON.
	archiveURL string
	redirectTo string
}

func newFixture(t *testing.T, goos string, archive []byte) *fixture {
	t.Helper()
	f := &fixture{opts: Options{CurrentVersion: "v0.1.0", GOOS: goos, GOARCH: "amd64"}, files: map[string][]byte{}}
	f.archiveName = "rikki_1.0.0_" + goos + "_amd64.tar.gz"
	exeName := "rikki"
	if goos == "windows" {
		f.archiveName = "rikki_1.0.0_windows_amd64.zip"
		exeName = "rikki.exe"
	}
	f.files[f.archiveName] = archive
	f.files[ChecksumsName] = []byte(checksumLine(f.archiveName, archive))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("User-Agent") != "rikki/v0.1.0" {
			http.Error(w, "bad headers", http.StatusBadRequest)
			return
		}
		archiveURL := f.archiveURL
		if archiveURL == "" {
			archiveURL = f.server.URL + "/download/" + f.archiveName
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.0.0",
			"assets": []map[string]string{
				{"name": f.archiveName, "browser_download_url": archiveURL},
				{"name": ChecksumsName, "browser_download_url": f.server.URL + "/download/" + ChecksumsName},
			},
		})
	})
	mux.HandleFunc("GET /download/{name}", func(w http.ResponseWriter, r *http.Request) {
		data, ok := f.files[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, f.redirectTo, http.StatusFound)
	})
	f.server = httptest.NewTLSServer(mux)
	t.Cleanup(f.server.Close)

	dir := t.TempDir()
	f.exe = filepath.Join(dir, exeName)
	if err := os.WriteFile(f.exe, []byte(oldBinary), 0o750); err != nil {
		t.Fatal(err)
	}
	host, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	f.repo = NewRepository("v0.1.0")
	f.repo.Endpoint = f.server.URL + "/releases/latest"
	f.repo.HTTPClient = f.server.Client()
	f.repo.AllowedHosts = []string{host.Host}
	f.repo.Executable = func() (string, error) { return f.exe, nil }
	f.repo.GOOS = goos
	return f
}

func (f *fixture) run(t *testing.T, ctx context.Context) (Result, error) {
	t.Helper()
	return Run(ctx, f.opts, f.repo)
}

// assertUnchanged checks that the executable still holds the old binary and no temporary or backup file is left.
func (f *fixture) assertUnchanged(t *testing.T) {
	t.Helper()
	f.assertBinary(t, oldBinary)
}

func (f *fixture) assertBinary(t *testing.T, want string) {
	t.Helper()
	data, err := os.ReadFile(f.exe)
	if err != nil || string(data) != want {
		t.Fatalf("executable = %q, %v; want %q", data, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(f.exe))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("leftover files next to the executable: %q", names)
	}
}

func TestRepositoryUpdatesTarGz(t *testing.T) {
	f := newFixture(t, "linux", tarGz(t, entry{name: "README.md", body: "readme"}, entry{name: "rikki", body: newBinary}))
	got, err := f.run(t, context.Background())
	if err != nil || !got.Updated || got.LatestVersion != "v1.0.0" {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	f.assertBinary(t, newBinary)
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(f.exe); err != nil || info.Mode().Perm() != 0o750 {
			t.Fatalf("mode = %v, %v; want 0750", info.Mode(), err)
		}
	}
}

func TestRepositoryUpdatesZipWithBackup(t *testing.T) {
	f := newFixture(t, "windows", zipArchive(t, entry{name: "LICENSE", body: "license"}, entry{name: "rikki.exe", body: newBinary}))
	if err := os.WriteFile(f.exe+backupExtension, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := f.run(t, context.Background())
	if err != nil || !got.Updated {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	f.assertBinary(t, newBinary)
}

func TestRepositoryCheckOnly(t *testing.T) {
	f := newFixture(t, "linux", tarGz(t, entry{name: "rikki", body: newBinary}))
	f.opts.CheckOnly = true
	got, err := f.run(t, context.Background())
	if err != nil || !got.UpdateAvailable || got.Updated {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	f.assertUnchanged(t)
}

func TestRepositoryFailuresKeepBinary(t *testing.T) {
	good := func(t *testing.T) []byte { return tarGz(t, entry{name: "rikki", body: newBinary}) }
	for _, tc := range []struct {
		name    string
		goos    string
		archive func(t *testing.T) []byte
		setup   func(f *fixture)
		ctx     func() context.Context
		wantErr string
	}{
		{name: "sha256 mismatch", archive: good, wantErr: "SHA-256 mismatch",
			setup: func(f *fixture) { f.files[ChecksumsName] = []byte(checksumLine(f.archiveName, []byte("other"))) }},
		{name: "non-https url", archive: good, wantErr: "non-HTTPS",
			setup: func(f *fixture) {
				f.archiveURL = strings.Replace(f.server.URL, "https://", "http://", 1) + "/download/" + f.archiveName
			}},
		{name: "redirect to disallowed host", archive: good, wantErr: "not allowed",
			setup: func(f *fixture) {
				f.archiveURL = f.server.URL + "/redirect"
				f.redirectTo = strings.Replace(f.server.URL, "127.0.0.1", "localhost", 1) + "/download/" + f.archiveName
			}},
		{name: "redirect to http", archive: good, wantErr: "non-HTTPS",
			setup: func(f *fixture) {
				f.archiveURL = f.server.URL + "/redirect"
				f.redirectTo = strings.Replace(f.server.URL, "https://", "http://", 1) + "/download/" + f.archiveName
			}},
		{name: "tar zip slip", wantErr: "unsafe path",
			archive: func(t *testing.T) []byte {
				return tarGz(t, entry{name: "../evil", body: "evil"}, entry{name: "rikki", body: newBinary})
			}},
		{name: "tar absolute path", wantErr: "unsafe path",
			archive: func(t *testing.T) []byte { return tarGz(t, entry{name: "/tmp/rikki", body: newBinary}) }},
		{name: "tar symlink", wantErr: "not a regular file",
			archive: func(t *testing.T) []byte { return tarGz(t, entry{name: "rikki", body: "/bin/sh", symlink: true}) }},
		{name: "zip zip slip", goos: "windows",
			archive: func(t *testing.T) []byte {
				return zipArchive(t, entry{name: "../evil", body: "evil"}, entry{name: "rikki.exe", body: newBinary})
			}},
		{name: "zip symlink", goos: "windows", wantErr: "not a regular file",
			archive: func(t *testing.T) []byte {
				return zipArchive(t, entry{name: "rikki.exe", body: "C:/Windows/notepad.exe", symlink: true})
			}},
		{name: "binary missing", wantErr: `no "rikki"`,
			archive: func(t *testing.T) []byte { return tarGz(t, entry{name: "rikki-other", body: newBinary}) }},
		{name: "api response too large", archive: good, wantErr: "size limit",
			setup: func(f *fixture) { f.repo.maxAPIResponse = 16 }},
		{name: "checksums too large", archive: good, wantErr: "size limit",
			setup: func(f *fixture) { f.repo.maxChecksums = 16 }},
		{name: "archive too large", archive: good, wantErr: "size limit",
			setup: func(f *fixture) { f.repo.maxArchive = 16 }},
		{name: "binary too large", archive: good, wantErr: "size limit",
			setup: func(f *fixture) { f.repo.maxBinary = 4 }},
		{name: "canceled context", archive: good, wantErr: "context canceled",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			goos := tc.goos
			if goos == "" {
				goos = "linux"
			}
			f := newFixture(t, goos, tc.archive(t))
			if tc.setup != nil {
				tc.setup(f)
			}
			ctx := context.Background()
			if tc.ctx != nil {
				ctx = tc.ctx()
			}
			got, err := f.run(t, ctx)
			if err == nil || got.Updated || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Run = %+v, %v; want error containing %q", got, err, tc.wantErr)
			}
			f.assertUnchanged(t)
		})
	}
}

func TestRepositoryRollbackOnPlacementFailure(t *testing.T) {
	f := newFixture(t, "windows", zipArchive(t, entry{name: "rikki.exe", body: newBinary}))
	var renames []string
	f.repo.rename = func(oldpath, newpath string) error {
		renames = append(renames, filepath.Base(oldpath)+"->"+filepath.Base(newpath))
		if filepath.Base(newpath) == "rikki.exe" && !strings.HasSuffix(oldpath, backupExtension) {
			return errors.New("placement failed")
		}
		return os.Rename(oldpath, newpath)
	}
	got, err := f.run(t, context.Background())
	if err == nil || got.Updated || !strings.Contains(err.Error(), "placement failed") {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	if len(renames) != 3 || renames[0] != "rikki.exe->rikki.exe.old" || renames[2] != "rikki.exe.old->rikki.exe" {
		t.Fatalf("renames = %q, want backup, placement and restore", renames)
	}
	f.assertUnchanged(t)
}

func TestRepositoryBackupFailureKeepsBinary(t *testing.T) {
	f := newFixture(t, "windows", zipArchive(t, entry{name: "rikki.exe", body: newBinary}))
	f.repo.rename = func(oldpath, newpath string) error { return errors.New("backup failed") }
	if _, err := f.run(t, context.Background()); err == nil || !strings.Contains(err.Error(), "backup failed") {
		t.Fatalf("Run error = %v", err)
	}
	f.assertUnchanged(t)
}

func TestCheckURLDefaults(t *testing.T) {
	repo := NewRepository("v1.0.0")
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"https://api.github.com/repos/withnic/rikki/releases/latest", true},
		{"https://github.com/withnic/rikki/releases/download/v1.0.0/checksums.txt", true},
		{"https://objects.githubusercontent.com/x", true},
		{"https://release-assets.githubusercontent.com:443/x", true},
		{"http://api.github.com/x", false},
		{"https://api.github.com:8443/x", false},
		{"https://github.com.evil.example/x", false},
		{"https://example.com/x", false},
		{"file:///etc/passwd", false},
	} {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.checkURL(u); (err == nil) != tc.ok {
			t.Errorf("checkURL(%s) = %v, want ok=%v", tc.raw, err, tc.ok)
		}
	}
	if !slices.Equal(DefaultAllowedHosts, []string{"api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}) {
		t.Errorf("DefaultAllowedHosts = %q", DefaultAllowedHosts)
	}
}
