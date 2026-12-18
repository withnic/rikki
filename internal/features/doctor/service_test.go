package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type probeStub struct {
	goVersion   string
	goErr       error
	sqlcVersion string
	sqlcErr     error
	mode        string
	modeErr     error
	tools       []string
}

func (p *probeStub) GoVersion(context.Context) (string, error) {
	return p.goVersion, p.goErr
}

func (p *probeStub) ToolVersion(_ context.Context, name string) (string, error) {
	p.tools = append(p.tools, name)
	return p.sqlcVersion, p.sqlcErr
}

func (*probeStub) Platform() (os, arch string) { return "linux", "amd64" }

func (p *probeStub) ProjectDBMode() (string, error) { return p.mode, p.modeErr }

func TestDiagnoseGoVersion(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		err          error
		want         CheckStatus
		detail       string
	}{
		{"old", "go version go1.22.9 linux/amd64", nil, Fail, "below"},
		{"minimum", "go version go1.23.0 linux/amd64\n", nil, OK, "go1.23.0"},
		{"newer", "go version go1.24.1 windows/amd64", nil, OK, "go1.24.1"},
		{"experiment", "go version go1.24.1 X:nocoverageredesign linux/amd64", nil, OK, "go1.24.1"},
		{"vendor build", "go version go1.24.1 (Red Hat 1.24.1-2.el9_5) linux/amd64", nil, OK, "go1.24.1"},
		{"old vendor build", "go version go1.22.9 (Red Hat 1.22.9-2.el9_5) linux/amd64", nil, Fail, "below"},
		{"minimum prerelease", "go1.23rc1", nil, Fail, "below"},
		{"newer prerelease", "go1.24rc1", nil, OK, "go1.24rc1"},
		{"missing", "", errors.New("go not found"), Fail, "not found"},
		{"timeout", "", context.DeadlineExceeded, Fail, "deadline exceeded"},
		{"bad release", "go version go1.24.1rc1 linux/amd64", nil, Fail, "invalid"},
		{"bad prefix", "unexpected go1.24.1", nil, Fail, "invalid"},
		{"bad platform", "go version go1.24.1 linux", nil, Fail, "invalid"},
		{"extra line", "go version go1.24.1 linux/amd64\nextra", nil, Fail, "invalid"},
		{"multiline metadata", "go version go1.24.1 X:systemcrypto\nlinux/amd64", nil, Fail, "invalid"},
		{"leading zero", "go1.024.1", nil, Fail, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &probeStub{goVersion: tc.output, goErr: tc.err, mode: "mongo"}
			report := Diagnose(context.Background(), probe)
			item := report.Items[0]
			if item.Name != "go" || item.Status != tc.want || !strings.Contains(item.Detail, tc.detail) ||
				report.HasFailure() != (tc.want == Fail) {
				t.Fatalf("diagnosis = %+v", report)
			}
		})
	}
}

func TestDiagnoseSQLC(t *testing.T) {
	for _, tc := range []struct {
		name, mode, output string
		err                error
		want               CheckStatus
		probed             bool
	}{
		{"postgres installed", "postgres", "v1.28.0\n", nil, OK, true},
		{"postgres missing", "postgres", "", errors.New("sqlc not found"), Fail, true},
		{"sqlite installed", "sqlite", "v1.28.0", nil, OK, true},
		{"sqlite missing", "sqlite", "", errors.New("sqlc not found"), Fail, true},
		{"sqlite timed out", "sqlite", "", context.DeadlineExceeded, Fail, true},
		{"invalid output", "postgres", "unknown", nil, Fail, true},
		{"spanner skips", "spanner", "", errors.New("sqlc not found"), OK, false},
		{"mongo skips", "mongo", "", errors.New("sqlc not found"), OK, false},
		{"outside project", "", "v1.28.0", nil, OK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &probeStub{goVersion: "go1.24.1", mode: tc.mode, sqlcVersion: tc.output, sqlcErr: tc.err}
			report := Diagnose(context.Background(), probe)
			item := report.Items[len(report.Items)-1]
			if item.Name != "sqlc" || item.Status != tc.want ||
				report.HasFailure() != (tc.want == Fail) || report.OS != "linux" || report.Arch != "amd64" {
				t.Fatalf("diagnosis = %+v", report)
			}
			if tc.probed {
				if len(probe.tools) != 1 || probe.tools[0] != "sqlc" {
					t.Fatalf("tool calls = %v, want [sqlc]", probe.tools)
				}
			} else if len(probe.tools) != 0 {
				t.Fatalf("unexpected tool calls: %v", probe.tools)
			}
			if tc.mode == "" {
				warning := report.Items[0]
				if report.DBMode != "postgres" || warning.Status != Warn ||
					!strings.Contains(warning.Detail, "rikki.json not found") {
					t.Fatalf("fallback diagnosis = %+v", report)
				}
			}
		})
	}
}

func TestDiagnoseInvalidProjectConfig(t *testing.T) {
	probe := &probeStub{goVersion: "go1.24.1", modeErr: errors.New("invalid db_mode")}
	report := Diagnose(context.Background(), probe)
	if !report.HasFailure() || report.Items[0].Name != "rikki.json" ||
		!strings.Contains(report.Items[0].Detail, "invalid db_mode") || len(probe.tools) != 0 {
		t.Fatalf("diagnosis = %+v, tool calls = %v", report, probe.tools)
	}
}
