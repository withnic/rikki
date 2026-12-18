package scaffold

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"io/fs"
	"regexp"
	"strings"
	"text/template"

	"github.com/withnic/rikki/internal/shared/config"
)

//go:embed templates
var templates embed.FS

func renderInit(in InitInput) ([]GeneratedFile, error) {
	versions := map[string]string{
		config.DBPostgres: "v5.7.5",
		config.DBSQLite:   "v1.34.5",
		config.DBSpanner:  "v1.75.0",
		config.DBMongo:    "v2.1.0",
	}
	data := struct {
		InitInput
		FeaturesDir string
		Driver      string
		Version     string
		SQL         bool
	}{
		InitInput:   in,
		FeaturesDir: config.DefaultFeaturesDir,
		Driver:      config.DefaultAllowedModules(in.DBMode)[0],
		Version:     versions[in.DBMode],
		SQL:         in.DBMode == config.DBPostgres || in.DBMode == config.DBSQLite,
	}
	dirs := []string{"templates/common", "templates/" + in.DBMode}
	if data.SQL {
		dirs = append(dirs, "templates/sql")
	}

	files, err := renderFiles(dirs, data)
	if err != nil {
		return nil, fmt.Errorf("render project templates: %w", err)
	}
	return files, nil
}

func renderFiles(dirs []string, data any) ([]GeneratedFile, error) {
	var files []GeneratedFile
	for _, dir := range dirs {
		err := fs.WalkDir(templates, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			target := strings.TrimSuffix(strings.TrimPrefix(name, dir+"/"), ".tmpl")
			if target == "arch_test.go" {
				content, err := templates.ReadFile(name)
				if err != nil {
					return err
				}
				files = append(files, GeneratedFile{Path: target, Data: content})
				return nil
			}
			tmpl, err := template.New(entry.Name()).Funcs(template.FuncMap{"quoteRegexp": regexp.QuoteMeta}).ParseFS(templates, name)
			if err != nil {
				return err
			}
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, data); err != nil {
				return err
			}
			content := buf.Bytes()
			if strings.HasSuffix(target, ".go") {
				content, err = format.Source(content)
				if err != nil {
					return fmt.Errorf("format %s: %w", name, err)
				}
			}
			files = append(files, GeneratedFile{Path: target, Data: content})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
