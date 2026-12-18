package check

import (
	"slices"
	"strings"
	"testing"
)

func TestParseRequires(t *testing.T) {
	source := `module example.com/app
go 1.23

require github.com/jackc/pgx/v5 v5.7.0
require( // group
	// a comment
	"golang.org/x/crypto" v0.1.0 // indirect
	go.mongodb.org/mongo-driver/v2 v2.0.0// indirect; explanation
	example.com/direct v1.0.0 // not indirect
)
replace (
	example.com/direct => "./local//module"
)
require modernc.org/sqlite v1.0.0
require ()
`
	want := []GoModRequire{
		{"github.com/jackc/pgx/v5", 4, false},
		{"golang.org/x/crypto", 7, true},
		{"go.mongodb.org/mongo-driver/v2", 8, true},
		{"example.com/direct", 9, false},
		{"modernc.org/sqlite", 14, false},
	}
	got, err := parseRequires([]byte(strings.ReplaceAll(source, "\n", "\r\n")))
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parseRequires = %+v, %v, want %+v", got, err, want)
	}
}

func TestParseRequiresError(t *testing.T) {
	for _, source := range []string{"require example.com/dep", "require (\nexample.com/dep v1.0.0\n"} {
		if _, err := parseRequires([]byte(source)); err == nil || !strings.HasPrefix(err.Error(), "go.mod:1:") {
			t.Fatalf("parseRequires(%q) error = %v", source, err)
		}
	}
}
