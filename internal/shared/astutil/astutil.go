package astutil

import (
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/withnic/rikki/internal/shared/fssafe"
)

type Field struct {
	Name string
	Type string
}

type Import struct {
	Path string
	Line int
}

var ErrFeaturesDirMissing = errors.New("features directory is missing")

// IsFeatureDirName reports whether Go package discovery considers the name.
func IsFeatureDirName(name string) bool {
	return name != "testdata" && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// FeatureDirs lists immediate feature directories within the project boundary.
func FeatureDirs(root, featuresDir string, include func(string) bool) ([]string, error) {
	dir, err := fssafe.ResolveWithinRoot(root, featuresDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFeaturesDirMissing
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if !include(name) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			resolved, err := fssafe.ResolveWithinRoot(root, featuresDir+"/"+name)
			if err != nil {
				return nil, err
			}
			info, err := os.Stat(resolved)
			if err != nil {
				return nil, err
			}
			if !info.IsDir() {
				continue
			}
		} else if !entry.IsDir() {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

// ParseFeature parses a feature directory's immediate Go files in filename order.
func ParseFeature(root, featureDir string) (*token.FileSet, []*ast.File, error) {
	dir, err := fssafe.ResolveWithinRoot(root, featureDir)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		relative := path.Join(featureDir, entry.Name())
		src, err := fssafe.ReadFile(root, relative)
		if err != nil {
			return nil, nil, err
		}
		file, err := parser.ParseFile(fset, relative, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, file)
	}
	return fset, files, nil
}

var routePatternFormat = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) /[^[:space:]]*$`)

// ValidRoutePatternFormat reports whether pattern matches "<METHOD> /<path>".
func ValidRoutePatternFormat(pattern string) bool {
	return routePatternFormat.MatchString(pattern)
}

// NewRouteRegistry returns a fresh validator backed by net/http.ServeMux.
func NewRouteRegistry() func(string) error {
	mux := http.NewServeMux()
	return func(pattern string) (err error) {
		// ServeMux reports invalid and conflicting patterns by panicking.
		defer func() {
			if failure := recover(); failure != nil {
				err = fmt.Errorf("%v", failure)
			}
		}()
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
		return nil
	}
}

func RoutePattern(files []*ast.File) (string, error) {
	for _, file := range files {
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				value := spec.(*ast.ValueSpec)
				for i, name := range value.Names {
					if name.Name != "RoutePattern" {
						continue
					}
					if i < len(value.Values) {
						lit, ok := value.Values[i].(*ast.BasicLit)
						if ok && lit.Kind == token.STRING {
							return strconv.Unquote(lit.Value)
						}
					}
					return "", fmt.Errorf("RoutePattern must be a string literal")
				}
			}
		}
	}
	return "", fmt.Errorf("RoutePattern constant not found")
}

// FindFunc returns a package-level function, or nil if it is absent.
func FindFunc(files []*ast.File, name string) *ast.FuncDecl {
	for _, file := range files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return fn
			}
		}
	}
	return nil
}

func FindType(files []*ast.File, name string) *ast.TypeSpec {
	for _, file := range files {
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, spec := range group.Specs {
				typ := spec.(*ast.TypeSpec)
				if typ.Name.Name == name {
					return typ
				}
			}
		}
	}
	return nil
}

// StructFields returns one entry per declared field. Embedded fields have an empty Name.
func StructFields(files []*ast.File, name string) ([]Field, error) {
	typ := FindType(files, name)
	if typ == nil {
		return nil, fmt.Errorf("type %s not found", name)
	}
	structure, ok := typ.Type.(*ast.StructType)
	if !ok {
		return nil, fmt.Errorf("type %s is not a struct", name)
	}
	var fields []Field
	for _, field := range structure.Fields.List {
		var formatted strings.Builder
		if err := format.Node(&formatted, token.NewFileSet(), field.Type); err != nil {
			return nil, err
		}
		if len(field.Names) == 0 {
			fields = append(fields, Field{Type: formatted.String()})
		}
		for _, name := range field.Names {
			fields = append(fields, Field{Name: name.Name, Type: formatted.String()})
		}
	}
	return fields, nil
}

func Imports(fset *token.FileSet, file *ast.File) []Import {
	imports := make([]Import, 0, len(file.Imports))
	for _, spec := range file.Imports {
		value, _ := strconv.Unquote(spec.Path.Value) // The parser validated the import literal.
		imports = append(imports, Import{Path: value, Line: fset.PositionFor(spec.Pos(), false).Line})
	}
	return imports
}
