package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDependencies(t *testing.T) {
	internal := filepath.Join("..", "..", "internal")
	err := filepath.WalkDir(internal, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(internal, filename)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			if relative != "." && !strings.Contains(relative, "/") &&
				!slices.Contains([]string{"cli", "features", "shared", "core"}, relative) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(relative, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filename, nil, 0)
		if err != nil {
			return err
		}
		checkFile(t.Errorf, relative, fset, file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkFile(errorf func(string, ...any), filename string, fset *token.FileSet, file *ast.File) {
	const module = "github.com/withnic/rikki/internal/"
	layer, _, _ := strings.Cut(filename, "/")
	feature := featureName(filename)
	base := path.Base(filename)
	core := layer == "core" || feature != "" && (base == "service.go" || base == "model.go")
	var forbidden []string
	switch {
	case core:
		forbidden = []string{"os", "os/exec", "io/fs", "path/filepath", "net", "net/http", "database/sql", "flag", "github.com/spf13/cobra"}
	case layer == "cli":
		forbidden = []string{"database/sql", "os/exec"}
	}

	aliases := make(map[string]string)
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if importPath == "fmt" || importPath == "os" {
			aliases[name] = importPath
		}

		local, localImport := strings.CutPrefix(importPath, module)
		otherFeature := featureName(local)
		localLayer, _, _ := strings.Cut(local, "/")
		if slices.Contains(forbidden, importPath) ||
			localImport && feature != "" && otherFeature != "" && otherFeature != feature ||
			localImport && layer == "shared" && (localLayer == "cli" || localLayer == "features") {
			errorf("%s:%d: forbidden import %q", filename, fset.PositionFor(spec.Pos(), false).Line, importPath)
		}
	}
	if !core {
		return
	}

	report := func(pos token.Pos, pkg, name string) {
		if pkg == "fmt" && strings.HasPrefix(name, "Print") ||
			pkg == "os" && (name == "Stdout" || name == "Stderr") {
			errorf("%s:%d: forbidden use of %s.%s", filename, fset.PositionFor(pos, false).Line, pkg, name)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if qualifier, ok := selector.X.(*ast.Ident); ok && qualifier.Obj == nil {
				report(selector.Pos(), aliases[qualifier.Name], selector.Sel.Name)
			}
		}
		return true
	})
	for _, ident := range file.Unresolved {
		report(ident.Pos(), aliases["."], ident.Name)
	}
}

func TestDependencyRules(t *testing.T) {
	for _, tc := range []struct {
		filename, body string
		want           []string
	}{
		{"features/a/service.go", "import (p \"fmt\"; system \"os\"; \"flag\")\nvar _, _ = p.Printf, system.Stdout",
			[]string{`forbidden import "os"`, `forbidden import "flag"`, "forbidden use of fmt.Printf", "forbidden use of os.Stdout"}},
		{"features/a/model.go", "import . \"fmt\"\nvar _ = Println", []string{"forbidden use of fmt.Println"}},
		{"cli/app.go", "import (\"database/sql\"; \"os/exec\")", []string{`forbidden import "database/sql"`, `forbidden import "os/exec"`}},
		{"features/a/repository.go", "import (\"github.com/withnic/rikki/internal/features/b/sub\"; \"os/exec\")", []string{`forbidden import "github.com/withnic/rikki/internal/features/b/sub"`}},
		{"shared/config/config.go", "import (\"github.com/withnic/rikki/internal/features/a\"; \"github.com/withnic/rikki/internal/cli\")", []string{`forbidden import "github.com/withnic/rikki/internal/features/a"`, `forbidden import "github.com/withnic/rikki/internal/cli"`}},
		{"features/a/service.go", "import p \"fmt\"\nvar _ = p.Sprintf\nfunc f(p struct{ Println int }) { _ = p.Println }", nil},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.filename, "package example\n"+tc.body, 0)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			checkFile(func(format string, args ...any) {
				_, message, _ := strings.Cut(fmt.Sprintf(format, args...), ": ")
				got = append(got, message)
			}, tc.filename, fset, file)
			if !slices.Equal(got, tc.want) {
				t.Errorf("violations = %q, want %q", got, tc.want)
			}
		})
	}
}

func featureName(local string) string {
	remainder, ok := strings.CutPrefix(local, "features/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(remainder, "/")
	return name
}
