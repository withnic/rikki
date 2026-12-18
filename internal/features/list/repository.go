package list

import (
	"errors"
	"fmt"
	"go/ast"
	"path"
	"strings"

	"github.com/withnic/rikki/internal/shared/astutil"
	"github.com/withnic/rikki/internal/shared/config"
)

type ProjectReader struct {
	StartDir string
}

func (p ProjectReader) ReadFeatures() ([]FeatureSummary, error) {
	root, cfg, err := config.ReadProject(p.StartDir)
	if err != nil {
		return nil, err
	}
	names, err := astutil.FeatureDirs(root, cfg.FeaturesDir, astutil.IsFeatureDirName)
	if errors.Is(err, astutil.ErrFeaturesDirMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	features := make([]FeatureSummary, 0, len(names))
	for _, name := range names {
		dir := path.Join(cfg.FeaturesDir, name)
		feature, err := readFeature(root, dir, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		features = append(features, feature)
	}
	return features, nil
}

func readFeature(root, dir, name string) (FeatureSummary, error) {
	fset, files, err := astutil.ParseFeature(root, dir)
	if err != nil {
		return FeatureSummary{}, err
	}
	var handler, core []*ast.File
	for _, file := range files {
		switch path.Base(fset.PositionFor(file.Package, false).Filename) {
		case "handler.go":
			handler = append(handler, file)
		case "core.go":
			core = append(core, file)
		}
	}
	pattern, err := astutil.RoutePattern(handler)
	if err != nil {
		return FeatureSummary{}, fmt.Errorf("handler.go: %w", err)
	}
	input, err := readFields(core, "Input")
	if err != nil {
		return FeatureSummary{}, fmt.Errorf("core.go: %w", err)
	}
	output, err := readFields(core, "Output")
	if err != nil {
		return FeatureSummary{}, fmt.Errorf("core.go: %w", err)
	}
	return FeatureSummary{Name: name, RoutePattern: pattern, InputFields: input, OutputFields: output}, nil
}

func readFields(files []*ast.File, name string) ([]FieldInfo, error) {
	fields, err := astutil.StructFields(files, name)
	if err != nil {
		return nil, err
	}
	var result []FieldInfo
	for _, field := range fields {
		name := field.Name
		if name == "" {
			// An embedded field takes its name from the unqualified type identifier.
			base, _, _ := strings.Cut(strings.TrimPrefix(field.Type, "*"), "[")
			name = base[strings.LastIndexByte(base, '.')+1:]
		}
		result = append(result, FieldInfo{Name: name, Type: field.Type})
	}
	return result, nil
}
