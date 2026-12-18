package check

import (
	"cmp"
	"fmt"
	"go/ast"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/withnic/rikki/internal/shared/astutil"
	"github.com/withnic/rikki/internal/shared/config"
)

var majorSuffix = regexp.MustCompile(`^/v[0-9]+$`)

var requiredFiles = []string{"handler.go", "core.go", "infra.go", "feature_test.go"}

var databaseImports = []string{
	"gorm.io", "github.com/jmoiron/sqlx", "entgo.io",
	"github.com/lib/pq", "github.com/mattn/go-sqlite3", "github.com/go-sql-driver/mysql",
	"github.com/jinzhu/gorm", "github.com/uptrace/bun", "github.com/go-pg/pg",
}

var coreImports = []string{"net/http", "net", "encoding/json", "os", "os/exec", "io/fs", "path/filepath"}

// Check evaluates a project snapshot without reading or modifying the project.
func Check(project ProjectSnapshot) CheckReport {
	var report CheckReport
	project.FeaturesDir = strings.ReplaceAll(project.FeaturesDir, "\\", "/")
	if project.FeaturesDir == "" {
		project.FeaturesDir = config.DefaultFeaturesDir
	}
	for _, feature := range project.Features {
		report.checkFeature(project, feature)
	}
	for _, req := range project.Requires {
		report.checkRequire(project, req)
	}
	slices.SortFunc(report.Violations, func(a, b Violation) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Rule, b.Rule), strings.Compare(a.Message, b.Message), strings.Compare(a.Hint, b.Hint))
	})
	return report
}

func (r *CheckReport) add(file string, line int, rule RuleID, message, hint string) {
	r.Violations = append(r.Violations, Violation{strings.ReplaceAll(file, "\\", "/"), line, rule, message, hint})
}

func (r *CheckReport) checkFeature(project ProjectSnapshot, feature FeatureSnapshot) {
	dir := project.FeaturesDir + "/" + feature.Name
	if config.ValidateFeatureName(feature.Name) != nil {
		r.add(dir, 1, ARCH001, "invalid feature directory name", "Rename the feature directory to a non-reserved strict snake_case name.")
	}
	present := make(map[string]bool, len(requiredFiles))
	for _, entry := range feature.Entries {
		file := dir + "/" + entry.Name
		if entry.IsDir {
			r.add(file, 1, ARCH001, "subdirectory inside a feature", "Move its contents into the feature's fixed files or out of the feature.")
			continue
		}
		if !strings.HasSuffix(entry.Name, ".go") {
			continue
		}
		if slices.Contains(requiredFiles, entry.Name) {
			present[entry.Name] = true
		} else {
			r.add(file, 1, ARCH001, "unexpected Go file", "Move the code into handler.go, core.go, infra.go, or feature_test.go and remove this file.")
		}
		if entry.AST != nil {
			r.checkSymbols(project, file, entry)
			r.checkImports(project, feature.Name, file, entry)
		}
	}
	for _, name := range requiredFiles {
		if !present[name] {
			r.add(dir+"/"+name, 1, ARCH001, "required file is missing", "Create "+name+" in this feature.")
		}
	}
}

func (r *CheckReport) checkSymbols(project ProjectSnapshot, file string, entry EntrySnapshot) {
	files := []*ast.File{entry.AST}
	report := func(node ast.Node, valid bool, signature string) {
		if valid {
			return
		}
		line := 1
		if node != nil {
			line = entry.Positions.PositionFor(node.Pos(), false).Line
		}
		r.add(file, line, ARCH002, "missing or invalid "+signature, "Declare "+signature+" in "+entry.Name+".")
	}
	checkType := func(name, kind string, matches func(ast.Expr) bool) {
		spec := astutil.FindType(files, name)
		if spec == nil {
			report(declarationNamed(entry.AST, name), false, kind)
			return
		}
		report(spec, !spec.Assign.IsValid() && spec.TypeParams == nil && matches(spec.Type), kind)
	}
	checkFunc := func(name, expected string, params, results []string) {
		fn := astutil.FindFunc(files, name)
		if fn == nil {
			report(declarationNamed(entry.AST, name), false, expected)
			return
		}
		report(fn, entry.matchesSignature(fn.Type, params, results), expected)
	}
	contextType := "context.Context"
	outputError := []string{"Output", "error"}
	switch entry.Name {
	case "handler.go":
		pattern, err := astutil.RoutePattern(files)
		report(declarationNamed(entry.AST, "RoutePattern"),
			err == nil && astutil.ValidRoutePatternFormat(pattern) && !entry.InvalidRoutePattern, `const RoutePattern = "<METHOD> /..."`)
		checkType("UseCase", "type UseCase func(context.Context, Input) (Output, error)", func(expr ast.Expr) bool {
			fn, ok := expr.(*ast.FuncType)
			return ok && entry.matchesSignature(fn, []string{contextType, "Input"}, outputError)
		})
		checkFunc("Handle", "func Handle(UseCase) http.HandlerFunc", []string{"UseCase"}, []string{"net/http.HandlerFunc"})
	case "core.go":
		checkType("Repository", "type Repository interface", func(expr ast.Expr) bool {
			_, ok := expr.(*ast.InterfaceType)
			return ok
		})
		for _, name := range []string{"Input", "Output"} {
			checkType(name, "type "+name+" struct", func(expr ast.Expr) bool {
				_, ok := expr.(*ast.StructType)
				return ok
			})
		}
		checkFunc("Execute", "func Execute(context.Context, Repository, Input) (Output, error)",
			[]string{contextType, "Repository", "Input"}, outputError)
	case "infra.go":
		binding, err := config.BindingForDB(project.DBMode, project.Module)
		if err == nil {
			_, member, _ := strings.Cut(binding.Type, ".")
			checkFunc("NewRepository", "func NewRepository("+binding.Type+") Repository",
				[]string{"*" + binding.ImportPath + "." + member}, []string{"Repository"})
		}
	}
}

// declarationNamed locates a declaration even when its kind is wrong.
func declarationNamed(file *ast.File, name string) ast.Node {
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Name.Name == name {
				return decl
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Name.Name == name {
						return spec
					}
				case *ast.ValueSpec:
					for _, ident := range spec.Names {
						if ident.Name == name {
							return ident
						}
					}
				}
			}
		}
	}
	return nil
}

func (entry EntrySnapshot) matchesSignature(fn *ast.FuncType, params, results []string) bool {
	return fn.TypeParams == nil && slices.Equal(entry.fieldTypes(fn.Params), params) &&
		slices.Equal(entry.fieldTypes(fn.Results), results)
}

func (entry EntrySnapshot) fieldTypes(fields *ast.FieldList) []string {
	var types []string
	if fields != nil {
		for _, field := range fields.List {
			typ := entry.typeName(field.Type)
			for range max(1, len(field.Names)) {
				types = append(types, typ)
			}
		}
	}
	return types
}

func (entry EntrySnapshot) typeName(expr ast.Expr) string {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return "*" + entry.typeName(expr.X)
	case *ast.SelectorExpr:
		if qualifier, ok := expr.X.(*ast.Ident); ok {
			for _, spec := range entry.AST.Imports {
				importPath, _ := strconv.Unquote(spec.Path.Value)
				name := importPath[strings.LastIndex(importPath, "/")+1:]
				if spec.Name != nil {
					name = spec.Name.Name
				}
				if name == qualifier.Name {
					return importPath + "." + expr.Sel.Name
				}
			}
		}
	}
	return ""
}

func within(value, prefix string) bool {
	return value == prefix || strings.HasPrefix(value, prefix+"/")
}

func (r *CheckReport) checkImports(project ProjectSnapshot, feature, file string, entry EntrySnapshot) {
	for _, imported := range astutil.Imports(entry.Positions, entry.AST) {
		if forbiddenImport(entry.Name, imported.Path, project.Module) {
			hint := "Move this dependency into infra.go and access it through Repository."
			if entry.Name == "core.go" && !isDatabaseImport(imported.Path, project.Module) {
				hint = "Move this dependency to handler.go or infra.go and pass plain data into Core."
			}
			r.add(file, imported.Line, ARCH003, fmt.Sprintf("forbidden import %q", imported.Path), hint)
		}
		prefix := project.Module + "/" + project.FeaturesDir + "/"
		if target, ok := strings.CutPrefix(imported.Path, prefix); ok {
			other, _, _ := strings.Cut(target, "/")
			if other != "" && other != feature {
				r.add(file, imported.Line, ARCH004, fmt.Sprintf("direct import of feature %q", other),
					"Remove the feature import and wire the features together outside the feature packages.")
			}
		}
	}
}

func forbiddenImport(file, imported, module string) bool {
	switch file {
	case "core.go":
		return slices.Contains(coreImports, imported) || isDatabaseImport(imported, module)
	case "handler.go":
		return isDatabaseImport(imported, module)
	}
	return false
}

func isDatabaseImport(imported, module string) bool {
	if imported == "database/sql" || within(imported, module+"/internal/db") {
		return true
	}
	for _, driver := range config.OfficialDriverFamilies() {
		if within(imported, driver.Path) {
			return true
		}
	}
	for _, prefix := range databaseImports {
		if within(imported, prefix) {
			return true
		}
	}
	return false
}

func (r *CheckReport) checkRequire(project ProjectSnapshot, req GoModRequire) {
	for _, driver := range config.OfficialDriverFamilies() {
		suffix, ok := strings.CutPrefix(req.Module, driver.Path)
		if ok && (suffix == "" || majorSuffix.MatchString(suffix)) && driver.Mode != project.DBMode {
			r.add("go.mod", req.Line, ARCH005, fmt.Sprintf("driver %q belongs to db_mode %s", req.Module, driver.Mode),
				"Remove this requirement and any dependency that brings it in. Use the driver for db_mode "+project.DBMode+".")
			return
		}
	}
	if !req.Indirect && !slices.Contains(project.AllowedModules, req.Module) {
		r.add("go.mod", req.Line, ARCH005, fmt.Sprintf("direct requirement %q is outside allowed_modules", req.Module),
			"Remove the requirement or explicitly permit the module in rikki.json allowed_modules.")
	}
}
