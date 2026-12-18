package scaffold

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/withnic/rikki/internal/shared/config"
	"github.com/withnic/rikki/internal/shared/fssafe"
)

type FileStore struct {
	ParentDir string
	link      func(oldname, newname string) error
}

func (s FileStore) CreateProject(name string, files []GeneratedFile, links []LinkSpec) (warnings []string, err error) {
	if strings.Contains(name, "/") {
		return nil, fmt.Errorf("expected a single project directory name, got %q", name)
	}
	if err := fssafe.ValidateRelativePath(name); err != nil {
		return nil, err
	}
	root := filepath.Join(s.ParentDir, name)
	// Mkdir reserves the name atomically, including against another init.
	if err := os.Mkdir(root, 0o755); err != nil {
		return nil, fmt.Errorf("create project directory: %w", err)
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(root); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("clean up project directory: %w", cleanupErr))
			}
		}
	}()

	return s.writeProject(root, files, links)
}

func (s FileStore) TargetName() (string, error) {
	abs, err := filepath.Abs(s.ParentDir)
	if err != nil {
		return "", err
	}
	return filepath.Base(abs), nil
}

func (s FileStore) InitProject(files []GeneratedFile, links []LinkSpec) (warnings []string, err error) {
	root, err := filepath.Abs(s.ParentDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read target directory: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		return nil, fmt.Errorf("target directory is not empty (found %q)", entry.Name())
	}

	created := make(map[string]bool)
	recordTopLevel := func(relPath string) {
		top, _, _ := strings.Cut(relPath, "/")
		if top != "" && top != ".git" {
			created[top] = true
		}
	}
	for _, file := range files {
		recordTopLevel(file.Path)
	}
	for _, link := range links {
		recordTopLevel(link.Target)
	}
	defer func() {
		if err != nil {
			for top := range created {
				if cleanupErr := os.RemoveAll(filepath.Join(root, top)); cleanupErr != nil {
					err = errors.Join(err, fmt.Errorf("clean up %s: %w", top, cleanupErr))
				}
			}
		}
	}()

	return s.writeProject(root, files, links)
}

func (s FileStore) writeProject(root string, files []GeneratedFile, links []LinkSpec) ([]string, error) {
	var warnings []string
	for _, file := range files {
		target, err := fssafe.ResolveWithinRoot(root, file.Path)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		if err := fssafe.WriteFileLF(root, file.Path, file.Data, 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", file.Path, err)
		}
	}
	for _, link := range links {
		copied, err := s.writeLink(root, link)
		if err != nil {
			return nil, err
		}
		if copied {
			warnings = append(warnings, fmt.Sprintf("hard links unavailable; copied %s to %s", link.Source, link.Target))
		}
	}
	return warnings, nil
}

func (s FileStore) writeLink(root string, link LinkSpec) (bool, error) {
	source, err := fssafe.ResolveWithinRoot(root, link.Source)
	if err != nil {
		return false, err
	}
	target, err := fssafe.ResolveWithinRoot(root, link.Target)
	if err != nil {
		return false, err
	}
	createLink := s.link
	if createLink == nil {
		createLink = os.Link
	}
	err = createLink(source, target)
	if err == nil {
		return false, nil
	}
	if !hardLinkUnsupported(err) {
		return false, err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return false, err
	}
	return true, fssafe.WriteFileLF(root, link.Target, data, 0o644)
}

func hardLinkUnsupported(err error) bool {
	if runtime.GOOS == "windows" {
		const (
			errorInvalidFunction = syscall.Errno(1)
			errorNotSupported    = syscall.Errno(50)
		)
		return errors.Is(err, errorInvalidFunction) || errors.Is(err, errorNotSupported)
	}
	// Linux filesystems without hard links can report EPERM (link(2)).
	return errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EPERM)
}

type ProjectStore struct {
	root string
	cfg  config.Config
}

func OpenProject(startDir string) (ProjectStore, error) {
	root, cfg, err := config.ReadProject(startDir)
	return ProjectStore{root: root, cfg: cfg}, err
}

func (s ProjectStore) ProjectConfig() config.Config {
	return s.cfg
}

func (s ProjectStore) CreateFeature(featuresDir, name string, files []GeneratedFile) (err error) {
	if strings.Contains(name, "/") {
		return fmt.Errorf("expected a single feature directory name, got %q", name)
	}
	if err := fssafe.ValidateRelativePath(name); err != nil {
		return err
	}
	parent, err := fssafe.ResolveWithinRoot(s.root, featuresDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create features directory: %w", err)
	}
	dir := filepath.Join(parent, name)
	// Reserve the literal entry so an existing directory or symlink is never followed.
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("feature %q already exists: %w", name, err)
		}
		return fmt.Errorf("create feature %q: %w", name, err)
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("clean up feature directory: %w", cleanupErr))
			}
		}
	}()

	for _, file := range files {
		if err := fssafe.WriteFileLF(dir, file.Path, file.Data, 0o644); err != nil {
			return fmt.Errorf("write feature file %s: %w", file.Path, err)
		}
	}
	return nil
}
