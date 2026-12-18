package scaffold

import (
	"bytes"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/shared/config"
)

type memoryStore struct {
	name  string
	files []GeneratedFile
	links []LinkSpec
}

func (m *memoryStore) CreateProject(name string, files []GeneratedFile, links []LinkSpec) ([]string, error) {
	m.name, m.files, m.links = name, files, links
	return []string{"test warning"}, nil
}

type memoryInPlaceStore struct {
	target string
	files  []GeneratedFile
	links  []LinkSpec
}

func (m *memoryInPlaceStore) TargetName() (string, error) {
	return m.target, nil
}

func (m *memoryInPlaceStore) InitProject(files []GeneratedFile, links []LinkSpec) ([]string, error) {
	m.files, m.links = files, links
	return []string{"init warning"}, nil
}

func TestNewPlan(t *testing.T) {
	common := []string{
		"rules/README.md", "rules/architecture/layers.yml", "rules/architecture/handler.rule.yml", "rules/architecture/core.rule.yml", "rules/architecture/infra.rule.yml", "rules/architecture/references_test.go", "rules/architecture/layers_test.go",
		"Makefile", "sgconfig.yml", "rules/ast-grep/no-repo-in-handler.yml", "rules/ast-grep/no-io-in-core.yml", "rules/ast-grep/no-db-in-handler-or-core.yml",
		"AGENTS.md", "arch_test.go", "cmd/server/main.go", "go.mod", "go.sum", "internal/bind_gen.go",
		"pkg/rikki/error.go", "pkg/rikki/handler.go", "pkg/rikki/rikki_test.go", "pkg/rikki/tx.go", "rikki.json",
	}
	sql := []string{"internal/db/db.go", "internal/db/query.sql", "internal/db/schema.sql", "sqlc.yaml"}
	for _, tc := range []struct {
		mode, driver, version string
		files                 []string
	}{
		{"postgres", "github.com/jackc/pgx/v5", "v5.7.5", sql},
		{"sqlite", "modernc.org/sqlite", "v1.34.5", sql},
		{"spanner", "cloud.google.com/go/spanner", "v1.75.0", []string{"internal/db/client.go", "internal/db/schema.sql"}},
		{"mongo", "go.mongodb.org/mongo-driver/v2", "v2.1.0", []string{"internal/db/client.go"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			const module = "example.com/my-app"
			store := &memoryStore{}
			result, err := New(InitInput{ProjectName: "demo_app", Module: module, DBMode: tc.mode}, store)
			if err != nil {
				t.Fatal(err)
			}
			if result.ProjectName != "demo_app" || store.name != "demo_app" || !slices.Equal(result.Warnings, []string{"test warning"}) {
				t.Fatalf("unexpected new result: %+v, name %q", result, store.name)
			}

			var paths []string
			contents := make(map[string][]byte)
			for _, file := range store.files {
				paths = append(paths, file.Path)
				contents[file.Path] = file.Data
			}
			wantPaths := append(slices.Clone(common), tc.files...)
			slices.Sort(paths)
			slices.Sort(wantPaths)
			if !slices.Equal(paths, wantPaths) {
				t.Fatalf("paths = %v, want %v", paths, wantPaths)
			}

			dbRule := string(contents["rules/ast-grep/no-db-in-handler-or-core.yml"])
			for _, path := range []string{tc.driver, module + "/internal/db"} {
				if !strings.Contains(dbRule, regexp.QuoteMeta(path)) {
					t.Errorf("DB rule does not match literal import path %q: %s", path, dbRule)
				}
			}

			gotConfig, err := config.Parse(bytes.NewReader(contents["rikki.json"]))
			wantConfig := config.Config{Version: 1, DBMode: tc.mode, Module: module, FeaturesDir: "internal/features", AllowedModules: []string{tc.driver, "go.yaml.in/yaml/v3"}}
			if err != nil || !reflect.DeepEqual(gotConfig, wantConfig) {
				t.Fatalf("config = %+v (%v), want %+v", gotConfig, err, wantConfig)
			}
			wantMod := "module " + module + "\n\ngo 1.23.0\n\nrequire " + tc.driver + " " + tc.version + "\nrequire go.yaml.in/yaml/v3 v3.0.6\n"
			if got := string(contents["go.mod"]); got != wantMod {
				t.Errorf("go.mod = %q, want %q", got, wantMod)
			}
			wantLinks := []LinkSpec{{"AGENTS.md", "CLAUDE.md"}, {"AGENTS.md", "GEMINI.md"}}
			if !slices.Equal(store.links, wantLinks) {
				t.Errorf("links = %+v, want %+v", store.links, wantLinks)
			}
		})
	}
}

func TestNewDefaults(t *testing.T) {
	store := &memoryStore{}
	if _, err := New(InitInput{ProjectName: "demo"}, store); err != nil {
		t.Fatal(err)
	}
	for _, file := range store.files {
		if file.Path == "rikki.json" {
			cfg, err := config.Parse(bytes.NewReader(file.Data))
			if err != nil || cfg.Module != "demo" || cfg.DBMode != config.DBPostgres {
				t.Fatalf("unexpected default config %+v (%v)", cfg, err)
			}
			return
		}
	}
	t.Fatal("missing rikki.json")
}

func TestNewRejectsInvalidInputs(t *testing.T) {
	for _, in := range []InitInput{
		{ProjectName: "../evil"}, {ProjectName: "a/b"}, {ProjectName: ".hidden"},
		{ProjectName: "a..b"}, {ProjectName: `a\b`}, {ProjectName: strings.Repeat("a", 65)},
		{ProjectName: "demo", DBMode: "mysql"},
		{ProjectName: "demo", Module: "../demo"}, {ProjectName: "demo", Module: "demo//app"},
		{ProjectName: "demo", Module: "demo/"}, {ProjectName: "demo", Module: "demo\nreplace"},
		{ProjectName: "demo", Module: "/demo"}, {ProjectName: "demo", Module: "demo/a b"},
	} {
		store := &memoryStore{}
		if _, err := New(in, store); err == nil || store.name != "" {
			t.Errorf("New(%+v) = %v, store called with %q", in, err, store.name)
		}
	}
}

func TestInitInPlace(t *testing.T) {
	t.Run("derives name from directory", func(t *testing.T) {
		store := &memoryInPlaceStore{target: "my_service"}
		result, err := Init(InitInput{DBMode: config.DBSQLite}, store)
		if err != nil {
			t.Fatal(err)
		}
		if result.ProjectName != "my_service" || len(store.files) == 0 || !slices.Equal(result.Warnings, []string{"init warning"}) {
			t.Fatalf("unexpected init result: %+v (files=%d)", result, len(store.files))
		}
	})

	t.Run("falls back to module base when directory name is invalid", func(t *testing.T) {
		store := &memoryInPlaceStore{target: "my service"}
		result, err := Init(InitInput{Module: "example.com/my_service", DBMode: config.DBPostgres}, store)
		if err != nil {
			t.Fatal(err)
		}
		if result.ProjectName != "my_service" || len(store.files) == 0 {
			t.Fatalf("unexpected init result: %+v", result)
		}
	})

	t.Run("rejects invalid directory name without explicit module", func(t *testing.T) {
		store := &memoryInPlaceStore{target: ".hidden"}
		if _, err := Init(InitInput{}, store); err == nil || len(store.files) != 0 {
			t.Fatalf("Init accepted invalid target name: %v", err)
		}
	})
}

type memoryFeatureStore struct {
	cfg   config.Config
	dir   string
	name  string
	files []GeneratedFile
}

func (m *memoryFeatureStore) ProjectConfig() config.Config {
	return m.cfg
}

func (m *memoryFeatureStore) CreateFeature(dir, name string, files []GeneratedFile) error {
	m.dir, m.name, m.files = dir, name, files
	return nil
}

func TestAddPlan(t *testing.T) {
	for _, tc := range []struct {
		mode, signature, dbImport string
	}{
		{"postgres", "q *db.Queries", "example.com/demo/internal/db"},
		{"sqlite", "q *db.Queries", "example.com/demo/internal/db"},
		{"spanner", "client *spanner.Client", "cloud.google.com/go/spanner"},
		{"mongo", "database *mongo.Database", "go.mongodb.org/mongo-driver/v2/mongo"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			store := &memoryFeatureStore{cfg: config.Config{
				DBMode: tc.mode, Module: "example.com/demo", FeaturesDir: "internal/slices",
			}}
			if err := Add(AddInput{FeatureName: "create_user"}, store); err != nil {
				t.Fatal(err)
			}
			if store.dir != "internal/slices" || store.name != "create_user" {
				t.Fatalf("destination = %s/%s", store.dir, store.name)
			}
			want := map[string][]string{
				"handler.go": {
					`const RoutePattern = "POST /api/v1/create_user"`,
					"type UseCase func(ctx context.Context, in Input) (Output, error)",
					"type Request struct", "Validate() error", "type Response struct",
					"func Handle(uc UseCase) http.HandlerFunc", "rikki.JSONHandler(",
					`"example.com/demo/pkg/rikki"`,
				},
				"core.go": {
					"type Repository interface", "type Input struct", "type Output struct",
					"func Execute(ctx context.Context, repo Repository, in Input) (Output, error)",
				},
				"infra.go":        {"func NewRepository(" + tc.signature + ") Repository", `"` + tc.dbImport + `"`},
				"feature_test.go": {"type mockRepository struct", "func TestExecute(", "func TestHandle("},
			}
			for _, file := range store.files {
				fragments, ok := want[file.Path]
				if !ok {
					t.Fatalf("unexpected file %q", file.Path)
				}
				delete(want, file.Path)
				for _, fragment := range append(fragments, "package create_user") {
					if !bytes.Contains(file.Data, []byte(fragment)) {
						t.Errorf("%s missing %q", file.Path, fragment)
					}
				}
			}
			if len(want) != 0 {
				t.Errorf("missing files: %v", want)
			}
		})
	}
}

func TestAddRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{"CreateUser", "create-user", "1user", "a__b", "user_", "func",
		"type", "internal", "init", "main", "testdata", "../escape", "", strings.Repeat("a", 65)} {
		t.Run(name, func(t *testing.T) {
			store := &memoryFeatureStore{}
			if err := Add(AddInput{FeatureName: name}, store); err == nil ||
				!strings.Contains(err.Error(), "invalid feature name") || store.files != nil {
				t.Fatalf("Add(%q) = %v, generated %d files", name, err, len(store.files))
			}
		})
	}
}
