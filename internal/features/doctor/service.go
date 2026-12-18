package doctor

import (
	"context"
	"fmt"
	"go/version"
	"regexp"
	"strings"

	"github.com/withnic/rikki/internal/shared/config"
)

type EnvProbe interface {
	GoVersion(ctx context.Context) (string, error)
	ToolVersion(ctx context.Context, name string) (string, error)
	Platform() (os, arch string)
	// ProjectDBMode returns an empty mode and nil error outside a project.
	ProjectDBMode() (string, error)
}

const minimumGo = "go1.23.0"

var (
	goOutput   = regexp.MustCompile(`^(?:go version (go[^\s]+)(?: [^\r\n]+)? [a-z0-9]+/[a-z0-9]+|(go[^\s]+))$`)
	goToken    = regexp.MustCompile(`^go[1-9][0-9]*\.[0-9]+(?:\.[0-9]+|(?:beta|rc)[1-9][0-9]*)?$`)
	sqlcOutput = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
)

func Diagnose(ctx context.Context, probe EnvProbe) DoctorReport {
	osName, arch := probe.Platform()
	mode, err := probe.ProjectDBMode()
	report := DoctorReport{OS: osName, Arch: arch, DBMode: mode}
	switch {
	case err != nil:
		report.Items = append(report.Items, CheckItem{"rikki.json", Fail, err.Error(), "Check the project configuration."})
	case mode == "":
		report.DBMode = config.DBPostgres
		report.Items = append(report.Items, CheckItem{"rikki.json", Warn, "rikki.json not found; using postgres defaults", ""})
	}

	output, err := probe.GoVersion(ctx)
	report.Items = append(report.Items, checkGoVersion(output, err))

	switch report.DBMode {
	case config.DBPostgres, config.DBSQLite:
		output, err := probe.ToolVersion(ctx, "sqlc")
		report.Items = append(report.Items, checkSQLCVersion(output, err))
	case config.DBSpanner, config.DBMongo:
		report.Items = append(report.Items, CheckItem{"sqlc", OK, "not required for " + report.DBMode, ""})
	}
	return report
}

func checkGoVersion(output string, err error) CheckItem {
	item := CheckItem{Name: "go", Status: Fail, Hint: "Install Go 1.23.0 or newer and ensure go is on PATH."}
	if err != nil {
		item.Detail = err.Error()
		return item
	}
	match := goOutput.FindStringSubmatch(strings.TrimSpace(output))
	if match == nil {
		item.Detail = fmt.Sprintf("invalid Go version output %q", output)
		return item
	}
	goVersion := match[1] + match[2]
	switch {
	case !goToken.MatchString(goVersion) || !version.IsValid(goVersion):
		item.Detail = fmt.Sprintf("invalid Go version %q", goVersion)
	case version.Compare(goVersion, minimumGo) < 0:
		item.Detail = fmt.Sprintf("%s is below %s", goVersion, minimumGo)
	default:
		return CheckItem{Name: "go", Status: OK, Detail: goVersion}
	}
	return item
}

func checkSQLCVersion(output string, err error) CheckItem {
	item := CheckItem{Name: "sqlc", Status: Fail, Hint: "Install sqlc and ensure it is on PATH."}
	if err != nil {
		item.Detail = err.Error()
		return item
	}
	value := strings.TrimSpace(output)
	if !sqlcOutput.MatchString(value) {
		item.Detail = fmt.Sprintf("invalid sqlc version output %q", output)
		return item
	}
	return CheckItem{Name: "sqlc", Status: OK, Detail: value}
}
