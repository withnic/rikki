package list

type FieldInfo struct {
	Name string
	Type string
}

type FeatureSummary struct {
	Name         string
	RoutePattern string
	InputFields  []FieldInfo
	OutputFields []FieldInfo
}

type ListReport struct {
	Features []FeatureSummary
}
