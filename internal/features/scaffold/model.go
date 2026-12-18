package scaffold

import "github.com/withnic/rikki/internal/shared/config"

type InitInput struct {
	ProjectName string
	Module      string
	DBMode      string
}

type GeneratedFile struct {
	Path string
	Data []byte
}

type LinkSpec struct {
	Source string
	Target string
}

type InitResult struct {
	ProjectName string
	Warnings    []string
}

type Store interface {
	CreateProject(name string, files []GeneratedFile, links []LinkSpec) ([]string, error)
}

type InPlaceStore interface {
	TargetName() (string, error)
	InitProject(files []GeneratedFile, links []LinkSpec) ([]string, error)
}

type AddInput struct {
	FeatureName string
}

type FeatureStore interface {
	ProjectConfig() config.Config
	CreateFeature(featuresDir, name string, files []GeneratedFile) error
}
