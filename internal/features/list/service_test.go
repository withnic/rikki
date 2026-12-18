package list

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/withnic/rikki/internal/shared/config"
)

type featureReaderStub []FeatureSummary

func (s featureReaderStub) ReadFeatures() ([]FeatureSummary, error) { return s, nil }

func TestList(t *testing.T) {
	empty, err := List(featureReaderStub(nil))
	if err != nil || len(empty.Features) != 0 {
		t.Fatalf("empty list = %+v, %v", empty, err)
	}
	reader := featureReaderStub{{Name: "zebra"}, {Name: "apple"}, {Name: "mango"}}
	report, err := List(reader)
	want := []FeatureSummary{{Name: "apple"}, {Name: "mango"}, {Name: "zebra"}}
	if err != nil || !reflect.DeepEqual(report.Features, want) {
		t.Fatalf("list = %+v, %v, want %+v", report, err, want)
	}
	if reader[0].Name != "zebra" {
		t.Fatalf("list reordered the reader's slice: %+v", reader)
	}
}

func TestListExtractsFields(t *testing.T) {
	root := t.TempDir()
	const featuresDir = "custom/features"
	cfg := config.Config{
		Version: 1, DBMode: config.DBSQLite, Module: "example.com/demo",
		FeaturesDir: featuresDir, AllowedModules: config.DefaultAllowedModules(config.DBSQLite),
	}
	if err := config.Write(root, cfg); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, filepath.FromSlash(featuresDir))
	for _, directory := range []string{"example", ".hidden", "_scratch", "testdata"} {
		if err := os.MkdirAll(filepath.Join(parent, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(parent, "example")
	for name, src := range map[string]string{
		"handler.go": "package example\nconst RoutePattern = \"POST /example\"\n",
		"core.go": `package example
import "time"

type Metadata[T any] struct{}
type Input struct {
	First, Last string
	IDs []int
	Alias *string
	Created time.Time
	*time.Location
	Metadata[time.Time]
}
type Output struct{}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report, err := List(ProjectReader{StartDir: dir})
	want := []FeatureSummary{{
		Name: "example", RoutePattern: "POST /example",
		InputFields: []FieldInfo{
			{"First", "string"}, {"Last", "string"}, {"IDs", "[]int"},
			{"Alias", "*string"}, {"Created", "time.Time"},
			{"Location", "*time.Location"}, {"Metadata", "Metadata[time.Time]"},
		},
	}}
	if err != nil || !reflect.DeepEqual(report.Features, want) {
		t.Fatalf("list = %+v, %v, want %+v", report, err, want)
	}
}
