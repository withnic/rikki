package bind

import "errors"

var ErrFeaturesDirMissing = errors.New("features directory does not exist")

type BindStore interface {
	ProjectConfig() (dbMode, module string)
	ListFeatures(include func(string) bool) ([]string, error)
	ReadFeature(name string, includeFile func(string) bool) (FeatureSpec, error)
	WriteBinding([]byte) error
}

type FeatureSpec struct {
	Name         string
	ImportPath   string
	RoutePattern string
}

type BindInput struct {
	DBMode   string
	Module   string
	Features []FeatureSpec
}

type BindResult struct {
	Source       []byte
	FeatureCount int
}
