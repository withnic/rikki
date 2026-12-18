package list

import (
	"cmp"
	"slices"
)

type FeatureReader interface {
	ReadFeatures() ([]FeatureSummary, error)
}

func List(reader FeatureReader) (ListReport, error) {
	features, err := reader.ReadFeatures()
	if err != nil {
		return ListReport{}, err
	}
	features = slices.Clone(features)
	slices.SortFunc(features, func(a, b FeatureSummary) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return ListReport{Features: features}, nil
}
