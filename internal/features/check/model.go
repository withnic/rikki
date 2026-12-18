package check

import (
	"fmt"
	"go/ast"
	"go/token"
)

type RuleID string

const (
	ARCH001 RuleID = "ARCH001"
	ARCH002 RuleID = "ARCH002"
	ARCH003 RuleID = "ARCH003"
	ARCH004 RuleID = "ARCH004"
	ARCH005 RuleID = "ARCH005"
)

type Violation struct {
	File    string
	Line    int
	Rule    RuleID
	Message string
	Hint    string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s — %s", v.File, v.Line, v.Rule, v.Message, v.Hint)
}

type CheckReport struct {
	Violations []Violation
}

type ProjectSnapshot struct {
	Module         string
	DBMode         string
	FeaturesDir    string
	AllowedModules []string
	Features       []FeatureSnapshot
	Requires       []GoModRequire
}

type FeatureSnapshot struct {
	Name    string
	Entries []EntrySnapshot
}

type EntrySnapshot struct {
	Name                string
	IsDir               bool
	AST                 *ast.File
	Positions           *token.FileSet
	InvalidRoutePattern bool
}

type GoModRequire struct {
	Module   string
	Line     int
	Indirect bool
}
