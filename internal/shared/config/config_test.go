package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const valid = `{"version":1,"db_mode":"sqlite","module":"example.com/app","allowed_modules":["modernc.org/sqlite"]}`

func TestParse(t *testing.T) {
	got, err := Parse(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{1, DBSQLite, "example.com/app", DefaultFeaturesDir, []string{DriverSQLite}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
	}{
		{"unknown", valid[:len(valid)-1] + `,"unknown":true}`, "unknown field"},
		{"mode", strings.Replace(valid, `"sqlite"`, `"other"`, 1), "db_mode"},
		{"version", strings.Replace(valid, ":1", ":2", 1), "version"},
		{"module", strings.Replace(valid, "example.com/app", "", 1), "module"},
		{"missing modules", `{"version":1,"db_mode":"sqlite","module":"app"}`, "allowed_modules"},
		{"traversal", valid[:len(valid)-1] + `,"features_dir":"internal/../features"}`, "features_dir"},
		{"unclean", valid[:len(valid)-1] + `,"features_dir":"internal//features"}`, "features_dir"},
		{"empty", valid[:len(valid)-1] + `,"features_dir":""}`, "features_dir"},
		{"null", valid[:len(valid)-1] + `,"features_dir":null}`, "features_dir"},
		{"absolute", valid[:len(valid)-1] + `,"features_dir":"/features"}`, "features_dir"},
		{"extra JSON", valid + "{}", "unexpected JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestWriteRead(t *testing.T) {
	root := t.TempDir()
	want := Config{1, DBSpanner, "example.com/app", "custom/features", DefaultAllowedModules(DBSpanner)}
	if err := Write(root, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, Filename))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "{\n  \"version\": 1,\n") || !strings.HasSuffix(string(data), "}\n") || strings.ContainsRune(string(data), '\r') {
		t.Fatalf("unexpected formatting: %q", data)
	}
	got, err := Read(root)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Read = %+v, %v, want %+v", got, err, want)
	}
}

func TestDefaultAllowedModules(t *testing.T) {
	for mode, driver := range map[string]string{
		DBPostgres: DriverPostgres, DBSQLite: DriverSQLite, DBSpanner: DriverSpanner, DBMongo: DriverMongo,
	} {
		if got := DefaultAllowedModules(mode); !reflect.DeepEqual(got, []string{driver}) {
			t.Errorf("%s: got %v, want %s", mode, got, driver)
		}
	}
}

func TestValidateFeatureName(t *testing.T) {
	for _, valid := range []string{"a", "create_user", "user_2_v1", strings.Repeat("a", 64)} {
		if err := ValidateFeatureName(valid); err != nil {
			t.Errorf("ValidateFeatureName(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"", "CreateUser", "1user", "create__user", "create_user_", "_user",
		"func", "select", "init", "main", "internal", "testdata", strings.Repeat("a", 65),
	} {
		if err := ValidateFeatureName(invalid); err == nil {
			t.Errorf("ValidateFeatureName(%q) accepted invalid name", invalid)
		}
	}
}

func TestOfficialDriverFamilies(t *testing.T) {
	got := OfficialDriverFamilies()
	if len(got) != 4 {
		t.Fatalf("OfficialDriverFamilies len = %d, want 4", len(got))
	}
	for _, family := range got {
		if err := ValidateDBMode(family.Mode); err != nil {
			t.Errorf("invalid mode in family %+v: %v", family, err)
		}
		if family.Path == "" {
			t.Errorf("empty path in family %+v", family)
		}
	}
}
