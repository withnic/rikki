package bind

import (
	"errors"
	"fmt"
	"go/ast"
	"slices"

	"github.com/withnic/rikki/internal/shared/astutil"
	"github.com/withnic/rikki/internal/shared/config"
	"github.com/withnic/rikki/internal/shared/fssafe"
)

const OutputPath = "internal/bind_gen.go"

type ProjectStore struct {
	root string
	cfg  config.Config
}

func OpenBindProject(startDir string) (*ProjectStore, error) {
	root, cfg, err := config.ReadProject(startDir)
	if err != nil {
		return nil, err
	}
	return &ProjectStore{root: root, cfg: cfg}, nil
}

func (p *ProjectStore) ProjectConfig() (dbMode, module string) {
	return p.cfg.DBMode, p.cfg.Module
}

func (p *ProjectStore) ListFeatures(include func(string) bool) ([]string, error) {
	names, err := astutil.FeatureDirs(p.root, p.cfg.FeaturesDir, include)
	if errors.Is(err, astutil.ErrFeaturesDirMissing) {
		return nil, ErrFeaturesDirMissing
	}
	return names, err
}

func (p *ProjectStore) ReadFeature(name string, includeFile func(string) bool) (FeatureSpec, error) {
	relative := p.cfg.FeaturesDir + "/" + name
	fset, files, err := astutil.ParseFeature(p.root, relative)
	if err != nil {
		return FeatureSpec{}, err
	}
	files = slices.DeleteFunc(files, func(file *ast.File) bool {
		return !includeFile(fset.PositionFor(file.Package, false).Filename)
	})
	pattern, err := astutil.RoutePattern(files)
	if err != nil {
		return FeatureSpec{}, err
	}
	return FeatureSpec{Name: name, ImportPath: p.cfg.Module + "/" + relative, RoutePattern: pattern}, nil
}

func (p *ProjectStore) WriteBinding(source []byte) error {
	if err := fssafe.WriteFileLF(p.root, OutputPath, source, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", OutputPath, err)
	}
	return nil
}

// NewRouteRegistry returns a fresh validator for one binding.
func NewRouteRegistry() func(string) error {
	return astutil.NewRouteRegistry()
}
