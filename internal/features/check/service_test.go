package check

import (
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/withnic/rikki/internal/shared/config"
)

const (
	featurePath   = "internal/features/create_user/"
	handlerSource = `package create_user
import ("context"; "net/http")
const RoutePattern = "POST /create_user"
type UseCase func(context.Context, Input) (Output, error)
func Handle(uc UseCase) http.HandlerFunc { return nil }
`
	coreSource = `package create_user
import "context"
type Repository interface{}
type Input struct{}
type Output struct{}
func Execute(ctx context.Context, repo Repository, in Input) (Output, error) { panic("stub") }
`
)

func goEntry(t *testing.T, name, source string) EntrySnapshot {
	t.Helper()
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return EntrySnapshot{Name: name, AST: file, Positions: positions}
}

func validProject(t *testing.T, mode string) ProjectSnapshot {
	t.Helper()
	const module = "example.com/myapp"
	binding, err := config.BindingForDB(mode, module)
	if err != nil {
		t.Fatal(err)
	}
	modules := config.DefaultAllowedModules(mode)
	return ProjectSnapshot{
		Module: module, DBMode: mode, AllowedModules: modules,
		Features: []FeatureSnapshot{{Name: "create_user", Entries: []EntrySnapshot{
			goEntry(t, "handler.go", handlerSource),
			goEntry(t, "core.go", coreSource),
			goEntry(t, "infra.go", "package create_user\nimport "+strconv.Quote(binding.ImportPath)+
				"\nfunc NewRepository(dep "+binding.Type+") Repository { return nil }\n"),
			goEntry(t, "feature_test.go", "package create_user\n"),
		}}},
		Requires: []GoModRequire{{modules[0], 5, false}, {"golang.org/x/crypto", 6, true}},
	}
}

func expectViolation(t *testing.T, project ProjectSnapshot, rule RuleID, path string, line int, hint string) {
	t.Helper()
	got := Check(project).Violations
	if len(got) != 1 || got[0].Rule != rule || got[0].File != path || got[0].Line != line ||
		got[0].Message == "" || !strings.Contains(got[0].Hint, hint) {
		t.Fatalf("violations = %+v, want %s %s:%d with hint %q", got, rule, path, line, hint)
	}
}

func TestCheckValid(t *testing.T) {
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		t.Run(mode, func(t *testing.T) {
			project := validProject(t, mode)
			if got := Check(project).Violations; len(got) != 0 {
				t.Fatalf("unexpected violations: %+v", got)
			}
			project.Features[0].Entries[0] = goEntry(t, "handler.go", strings.NewReplacer(
				`"context"`, `ctx "context"`, `"net/http"`, `h "net/http"`, "context.Context", "ctx.Context", "http.HandlerFunc", "h.HandlerFunc",
			).Replace(handlerSource))
			if got := Check(project).Violations; len(got) != 0 {
				t.Fatalf("unexpected violations for import aliases: %+v", got)
			}
		})
	}
}

func TestCheckPlacement(t *testing.T) {
	for _, name := range []string{"CreateUser", "create__user", "create_user_", "9user", "switch", "main", strings.Repeat("a", 65)} {
		project := validProject(t, "postgres")
		project.Features[0].Name = name
		expectViolation(t, project, ARCH001, "internal/features/"+name, 1, "Rename")
	}
	project := validProject(t, "postgres")
	project.FeaturesDir = `internal\features`
	feature := &project.Features[0]
	feature.Entries = append(feature.Entries, EntrySnapshot{Name: "nested", IsDir: true})
	expectViolation(t, project, ARCH001, featurePath+"nested", 1, "Move its contents")
	feature.Entries[len(feature.Entries)-1] = goEntry(t, "extra.go", "package create_user\n")
	expectViolation(t, project, ARCH001, featurePath+"extra.go", 1, "Move the code")

	for i, name := range requiredFiles {
		project := validProject(t, "postgres")
		feature := &project.Features[0]
		feature.Entries = slices.Delete(feature.Entries, i, i+1)
		expectViolation(t, project, ARCH001, featurePath+name, 1, "Create "+name)
	}
}

func TestCheckSymbols(t *testing.T) {
	for _, tc := range []struct {
		name        string
		index       int
		line        int
		hint        string
		old         string
		replacement string
	}{
		{"route variable", 0, 3, "RoutePattern", "const RoutePattern", "var RoutePattern"},
		{"route missing", 0, 1, "RoutePattern", "RoutePattern", "Other"},
		{"route expression", 0, 3, "RoutePattern", `"POST /create_user"`, `"POST " + "/create_user"`},
		{"route method", 0, 3, "RoutePattern", "POST", "nope"},
		{"route path", 0, 3, "RoutePattern", "/create_user", "create_user"},
		{"use case missing", 0, 1, "UseCase", "type UseCase", "type Other"},
		{"use case type", 0, 4, "UseCase", "func(context.Context, Input) (Output, error)", "string"},
		{"use case result", 0, 4, "UseCase", "(Output, error)", "(error, Output)"},
		{"use case alias", 0, 4, "UseCase", "type UseCase func", "type UseCase = func"},
		{"handle missing", 0, 1, "Handle", "func Handle", "func Other"},
		{"handle method", 0, 5, "Handle", "func Handle", "func (Input) Handle"},
		{"handle generic", 0, 5, "Handle", "Handle(", "Handle[T any]("},
		{"handle parameter", 0, 5, "Handle", "uc UseCase", "uc, other UseCase"},
		{"handle result", 0, 5, "Handle", "http.HandlerFunc", "http.Handler"},
		{"handle package", 0, 5, "Handle", `"net/http"`, `http "example.com/http"`},
		{"repository missing", 1, 1, "Repository", "type Repository", "type Other"},
		{"repository type", 1, 3, "Repository", "interface{}", "struct{}"},
		{"input missing", 1, 1, "Input", "type Input", "type Other"},
		{"input type", 1, 4, "Input", "type Input struct{}", "type Input string"},
		{"output missing", 1, 1, "Output", "type Output", "type Other"},
		{"output type", 1, 5, "Output", "type Output struct{}", "type Output int"},
		{"execute missing", 1, 1, "Execute", "func Execute", "func Other"},
		{"execute parameter", 1, 6, "Execute", "in Input", "in ...Input"},
		{"execute result", 1, 6, "Execute", "(Output, error)", "Output"},
		{"constructor missing", 2, 1, "NewRepository", "func NewRepository", "func Other"},
		{"constructor parameter", 2, 3, "NewRepository", "dep *db.Queries", "dep db.Queries"},
		{"constructor result", 2, 3, "NewRepository", ") Repository", ") any"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := validProject(t, "postgres")
			sources := []string{handlerSource, coreSource, `package create_user
import "example.com/myapp/internal/db"
func NewRepository(dep *db.Queries) Repository { return nil }
`}
			name := project.Features[0].Entries[tc.index].Name
			project.Features[0].Entries[tc.index] = goEntry(t, name, strings.Replace(sources[tc.index], tc.old, tc.replacement, 1))
			expectViolation(t, project, ARCH002, featurePath+name, tc.line, tc.hint)
		})
	}
}

func TestCheckImports(t *testing.T) {
	for _, file := range []string{"handler.go", "core.go"} {
		paths := []string{
			"database/sql", "example.com/myapp/internal/db", "github.com/jackc/pgx/v5/pgxpool",
			"modernc.org/sqlite", "cloud.google.com/go/spanner", "go.mongodb.org/mongo-driver/v2/mongo",
			"gorm.io/gorm", "github.com/jmoiron/sqlx", "entgo.io/ent",
		}
		if file == "core.go" {
			paths = append(paths, "net/http", "net", "encoding/json", "os", "os/exec", "io/fs", "path/filepath")
		}
		for _, imported := range paths {
			t.Run(file+"/"+imported, func(t *testing.T) {
				project := validProject(t, "postgres")
				i, source := 0, handlerSource
				if file == "core.go" {
					i, source = 1, coreSource
				}
				source = strings.Replace(source, "import ", "import _ "+strconv.Quote(imported)+"\nimport ", 1)
				project.Features[0].Entries[i] = goEntry(t, file, source)
				expectViolation(t, project, ARCH003, featurePath+file, 2, "Move")
			})
		}
	}
	project := validProject(t, "postgres")
	project.FeaturesDir = "custom/slices"
	project.Features[0].Entries[3] = goEntry(t, "feature_test.go", `package create_user
import (
	_ "example.com/myapp/custom/slices/create_user"
	_ "example.com/myapp/custom/slices_extra/other"
	_ "example.com/myapp/custom/slices/delete_user/helper"
)
`)
	expectViolation(t, project, ARCH004, "custom/slices/create_user/feature_test.go", 5, "Remove the feature import")
}

func TestCheckRequirements(t *testing.T) {
	project := validProject(t, "postgres")
	project.Requires = append(project.Requires, GoModRequire{"golang.org/x/crypto", 10, false})
	expectViolation(t, project, ARCH005, "go.mod", 10, "allowed_modules")
	for _, mode := range []string{"postgres", "sqlite", "spanner", "mongo"} {
		for _, driver := range config.OtherDBDrivers(mode) {
			for _, indirect := range []bool{true, false} {
				project := validProject(t, mode)
				project.Requires = append(project.Requires, GoModRequire{driver, 11, indirect})
				project.AllowedModules = append(project.AllowedModules, driver)
				expectViolation(t, project, ARCH005, "go.mod", 11, "Use the driver for db_mode "+mode)
			}
		}
	}
}

func TestCheckCoreStandardLibraryImportPaths(t *testing.T) {
	for _, imported := range []string{"net/url", "net/mail", "net/netip", "net/textproto", "os/user", "os/signal", "net", "os"} {
		t.Run(imported, func(t *testing.T) {
			project := validProject(t, "postgres")
			source := strings.Replace(coreSource, "import ", "import _ "+strconv.Quote(imported)+"\nimport ", 1)
			project.Features[0].Entries[1] = goEntry(t, "core.go", source)
			if imported == "net" || imported == "os" {
				expectViolation(t, project, ARCH003, featurePath+"core.go", 2, "Move this dependency to handler.go or infra.go")
			} else if got := Check(project).Violations; len(got) != 0 {
				t.Fatalf("unexpected violations: %+v", got)
			}
		})
	}
}

func TestCheckViolationOrder(t *testing.T) {
	project := validProject(t, "sqlite")
	project.Module = "example.com/other"
	project.FeaturesDir = "internal"
	feature := &project.Features[0]
	feature.Entries[1] = goEntry(t, "core.go", strings.Replace(coreSource, `import "context"`, `import (
	"context"
	_ "example.com/other/internal/db/queries"
	_ "os"
)`, 1))
	feature.Entries = append(feature.Entries, EntrySnapshot{Name: "extra.go"})
	project.Requires = []GoModRequire{{"example.com/second", 20, false}, {"example.com/first", 10, false}}
	got := Check(project).Violations
	want := []struct {
		file string
		line int
		rule RuleID
	}{
		{"go.mod", 10, ARCH005},
		{"go.mod", 20, ARCH005},
		{"internal/create_user/core.go", 4, ARCH003},
		{"internal/create_user/core.go", 4, ARCH004},
		{"internal/create_user/core.go", 5, ARCH003},
		{"internal/create_user/extra.go", 1, ARCH001},
		{"internal/create_user/infra.go", 3, ARCH002},
	}
	if len(got) != len(want) {
		t.Fatalf("violations = %+v", got)
	}
	for i, v := range want {
		if got[i].File != v.file || got[i].Line != v.line || got[i].Rule != v.rule {
			t.Fatalf("violation %d = %+v, want %+v", i, got[i], v)
		}
	}
	slices.Reverse(feature.Entries)
	slices.Reverse(project.Requires)
	if reordered := Check(project).Violations; !slices.Equal(reordered, got) {
		t.Fatalf("reordering inputs changed the report: %+v", reordered)
	}
}
