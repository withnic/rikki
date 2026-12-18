package fssafe

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ValidateRelativePath accepts clean, slash-separated paths below a root.
func ValidateRelativePath(relPath string) error {
	if relPath == "." || !fs.ValidPath(relPath) || strings.ContainsAny(relPath, "\\:\x00") ||
		!filepath.IsLocal(filepath.FromSlash(relPath)) {
		return fmt.Errorf("unsafe relative path %q", relPath)
	}
	for _, component := range strings.Split(relPath, "/") {
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
			return fmt.Errorf("unsafe relative path %q", relPath)
		}
	}
	return nil
}

// FindProjectRoot searches startDir and its ancestors for a regular rikki.json.
func FindProjectRoot(startDir string) (string, error) {
	dir, err := canonicalDir(startDir)
	if err != nil {
		return "", err
	}
	for {
		marker, err := ResolveWithinRoot(dir, "rikki.json")
		if err != nil {
			return "", err
		}
		info, err := os.Stat(marker)
		if err == nil {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("%s is not a regular file", DisplayPath(marker))
			}
			return dir, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("rikki.json not found above %q: %w", startDir, os.ErrNotExist)
		}
		dir = parent
	}
}

func canonicalDir(dir string) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q is not a directory", dir)
	}
	return resolved, nil
}

// ResolveWithinRoot resolves existing components and permits a missing suffix.
// Dangling links and links that resolve outside root are rejected.
func ResolveWithinRoot(root, relPath string) (string, error) {
	if err := ValidateRelativePath(relPath); err != nil {
		return "", err
	}
	root, err := canonicalDir(root)
	if err != nil {
		return "", err
	}

	current := root
	parts := strings.Split(relPath, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return filepath.Join(append([]string{current}, parts[i+1:]...)...), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		current, err = filepath.EvalSymlinks(current)
		if err != nil {
			return "", err
		}
		relative, err := filepath.Rel(root, current)
		if err != nil || !filepath.IsLocal(relative) {
			return "", fmt.Errorf("path %q resolves outside the project root", relPath)
		}
	}
	return current, nil
}

// ReadFile resolves relPath within root, verifies it is a regular file, and returns its contents.
func ReadFile(root, relPath string) ([]byte, error) {
	resolved, err := ResolveWithinRoot(root, relPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", relPath, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", relPath)
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relPath, err)
	}
	return data, nil
}

// WriteFileLF writes via a temporary file in the resolved destination directory.
// The parent directory must already exist.
func WriteFileLF(root, relPath string, data []byte, perm os.FileMode) error {
	target, err := ResolveWithinRoot(root, relPath)
	if err != nil {
		return err
	}
	if info, err := os.Stat(target); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%q is not a regular file", relPath)
		}
		perm = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), ".rikki-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(perm.Perm()); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

// DisplayPath formats an OS path using forward slashes.
func DisplayPath(path string) string {
	return filepath.ToSlash(path)
}
