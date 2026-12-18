package check

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/withnic/rikki/internal/shared/astutil"
	"github.com/withnic/rikki/internal/shared/config"
	"github.com/withnic/rikki/internal/shared/fssafe"
)

// ReadProject loads the local inputs to Check without invoking Go tooling.
func ReadProject(startDir string) (ProjectSnapshot, error) {
	root, cfg, err := config.ReadProject(startDir)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	return readProject(root, cfg)
}

func readProject(root string, cfg config.Config) (ProjectSnapshot, error) {
	project := ProjectSnapshot{
		Module: cfg.Module, DBMode: cfg.DBMode, FeaturesDir: cfg.FeaturesDir, AllowedModules: cfg.AllowedModules,
	}
	src, err := fssafe.ReadFile(root, "go.mod")
	if err != nil {
		return ProjectSnapshot{}, err
	}
	project.Requires, err = parseRequires(src)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	names, err := astutil.FeatureDirs(root, cfg.FeaturesDir, astutil.IsFeatureDirName)
	if errors.Is(err, astutil.ErrFeaturesDirMissing) {
		return project, nil
	}
	if err != nil {
		return ProjectSnapshot{}, err
	}
	for _, name := range names {
		feature, err := readFeature(root, cfg.FeaturesDir, name)
		if err != nil {
			return ProjectSnapshot{}, err
		}
		project.Features = append(project.Features, feature)
	}
	return project, nil
}

func readFeature(root, parent, name string) (FeatureSnapshot, error) {
	dir := parent + "/" + name
	resolved, err := fssafe.ResolveWithinRoot(root, dir)
	if err != nil {
		return FeatureSnapshot{}, err
	}
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return FeatureSnapshot{}, fmt.Errorf("read %s: %w", dir, err)
	}
	feature := FeatureSnapshot{Name: name}
	positions := token.NewFileSet()
	for _, entry := range entries {
		file := dir + "/" + entry.Name()
		item := EntrySnapshot{Name: entry.Name(), IsDir: entry.IsDir()}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := fssafe.ResolveWithinRoot(root, file)
			if err != nil {
				return FeatureSnapshot{}, err
			}
			info, err := os.Stat(target)
			if err != nil {
				return FeatureSnapshot{}, fmt.Errorf("stat %s: %w", file, err)
			}
			item.IsDir = info.IsDir()
		}
		if !item.IsDir && strings.HasSuffix(item.Name, ".go") {
			src, err := fssafe.ReadFile(root, file)
			if err != nil {
				return FeatureSnapshot{}, err
			}
			item.Positions = positions
			item.AST, err = parser.ParseFile(positions, file, src, parser.SkipObjectResolution)
			if err != nil {
				var parseErrors scanner.ErrorList
				if errors.As(err, &parseErrors) && len(parseErrors) > 0 {
					first := parseErrors[0]
					line := bytes.Count(src[:first.Pos.Offset], []byte("\n")) + 1
					return FeatureSnapshot{}, fmt.Errorf("%s:%d: Go syntax error: %s", file, line, first.Msg)
				}
				return FeatureSnapshot{}, fmt.Errorf("parse %s: %w", file, err)
			}
			if item.Name == "handler.go" {
				if pattern, err := astutil.RoutePattern([]*ast.File{item.AST}); err == nil {
					item.InvalidRoutePattern = astutil.NewRouteRegistry()(pattern) != nil
				}
			}
		}
		feature.Entries = append(feature.Entries, item)
	}
	return feature, nil
}

// Double-quoted tokens can contain spaces and comment markers. A comment
// begins at // outside a quoted token.
var modToken = regexp.MustCompile(`//.*|"(?:[^"\\]|\\.)*"|[^[:space:]()/"]+(?:/[^[:space:]()/"]+)*|[()]|[^[:space:]]`)

func parseRequires(src []byte) ([]GoModRequire, error) {
	var requires []GoModRequire
	var block string
	blockLine := 0
	for i, line := range strings.Split(string(src), "\n") {
		tokens := modToken.FindAllString(line, -1)
		var comment []string
		if len(tokens) > 0 && strings.HasPrefix(tokens[len(tokens)-1], "//") {
			comment = strings.Fields(strings.TrimPrefix(tokens[len(tokens)-1], "//"))
			tokens = tokens[:len(tokens)-1]
		}
		if len(tokens) == 0 {
			continue
		}
		switch {
		case block != "" && len(tokens) == 1 && tokens[0] == ")":
			block = ""
			continue
		case block == "" && len(tokens) == 3 && tokens[1] == "(" && tokens[2] == ")":
			continue
		case block == "" && len(tokens) == 2 && tokens[1] == "(":
			block, blockLine = tokens[0], i+1
			continue
		case block == "" && tokens[0] == "require":
			tokens = tokens[1:]
		case block == "require":
		default:
			continue
		}
		if len(tokens) != 2 || strings.ContainsAny(tokens[0], "()") || strings.ContainsAny(tokens[1], "()") {
			return nil, fmt.Errorf("go.mod:%d: expected require module and version", i+1)
		}
		module := tokens[0]
		if strings.HasPrefix(module, `"`) {
			var err error
			module, err = strconv.Unquote(module)
			if err != nil || module == "" {
				return nil, fmt.Errorf("go.mod:%d: invalid quoted module path", i+1)
			}
		}
		indirect := len(comment) == 1 && comment[0] == "indirect" || len(comment) > 1 && comment[0] == "indirect;"
		requires = append(requires, GoModRequire{module, i + 1, indirect})
	}
	if block == "require" {
		return nil, fmt.Errorf("go.mod:%d: unclosed require block", blockLine)
	}
	return requires, nil
}
