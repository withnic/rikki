package scaffold

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/withnic/rikki/internal/shared/config"
)

var (
	projectNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	modulePattern      = regexp.MustCompile(`^[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)*$`)
)

var agentLinks = []LinkSpec{
	{Source: "AGENTS.md", Target: "CLAUDE.md"},
	{Source: "AGENTS.md", Target: "GEMINI.md"},
}

func validProjectName(name string) bool {
	return projectNamePattern.MatchString(name) && !strings.Contains(name, "..")
}

func prepareProject(in InitInput) (InitInput, []GeneratedFile, error) {
	if !validProjectName(in.ProjectName) {
		return InitInput{}, nil, fmt.Errorf("invalid project name %q", in.ProjectName)
	}
	if in.Module == "" {
		in.Module = in.ProjectName
	}
	if !validModule(in.Module) {
		return InitInput{}, nil, fmt.Errorf("invalid module path %q", in.Module)
	}
	if in.DBMode == "" {
		in.DBMode = config.DBPostgres
	}
	if err := config.ValidateDBMode(in.DBMode); err != nil {
		return InitInput{}, nil, err
	}
	files, err := renderInit(in)
	if err != nil {
		return InitInput{}, nil, err
	}
	return in, files, nil
}

// New creates a new project directory and scaffolds the project files inside it.
func New(in InitInput, store Store) (InitResult, error) {
	prepared, files, err := prepareProject(in)
	if err != nil {
		return InitResult{}, err
	}
	warnings, err := store.CreateProject(prepared.ProjectName, files, agentLinks)
	if err != nil {
		return InitResult{}, err
	}
	return InitResult{ProjectName: prepared.ProjectName, Warnings: warnings}, nil
}

// Init scaffolds project files into an existing empty directory.
func Init(in InitInput, store InPlaceStore) (InitResult, error) {
	if in.ProjectName == "" {
		name, err := store.TargetName()
		if err != nil {
			return InitResult{}, err
		}
		in.ProjectName = name
	}
	if !validProjectName(in.ProjectName) && in.Module != "" && validModule(in.Module) {
		in.ProjectName = path.Base(in.Module)
	}
	prepared, files, err := prepareProject(in)
	if err != nil {
		return InitResult{}, err
	}
	warnings, err := store.InitProject(files, agentLinks)
	if err != nil {
		return InitResult{}, err
	}
	return InitResult{ProjectName: prepared.ProjectName, Warnings: warnings}, nil
}

func validModule(module string) bool {
	if !modulePattern.MatchString(module) || strings.Contains(module, "..") || strings.HasPrefix(module, "-") {
		return false
	}
	for _, part := range strings.Split(module, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") {
			return false
		}
		stem, _, _ := strings.Cut(strings.ToUpper(part), ".")
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
			"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return false
		}
	}
	return true
}

func Add(in AddInput, store FeatureStore) error {
	name := in.FeatureName
	if err := config.ValidateFeatureName(name); err != nil {
		return err
	}

	cfg := store.ProjectConfig()
	if !validModule(cfg.Module) {
		return fmt.Errorf("invalid module path %q", cfg.Module)
	}
	binding, err := config.BindingForDB(cfg.DBMode, cfg.Module)
	if err != nil {
		return err
	}
	data := struct {
		Name   string
		Module string
		config.DBBinding
	}{name, cfg.Module, binding}
	files, err := renderFiles([]string{"templates/feature"}, data)
	if err != nil {
		return fmt.Errorf("render feature templates: %w", err)
	}
	return store.CreateFeature(cfg.FeaturesDir, name, files)
}
