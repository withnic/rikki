package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"io"
	"regexp"
	"slices"

	"github.com/withnic/rikki/internal/shared/fssafe"
)

const (
	DBPostgres = "postgres"
	DBSQLite   = "sqlite"
	DBSpanner  = "spanner"
	DBMongo    = "mongo"

	DriverPostgres = "github.com/jackc/pgx/v5"
	DriverSQLite   = "modernc.org/sqlite"
	DriverSpanner  = "cloud.google.com/go/spanner"
	DriverMongo    = "go.mongodb.org/mongo-driver/v2"

	Filename           = "rikki.json"
	DefaultFeaturesDir = "internal/features"
)

type Config struct {
	Version        int      `json:"version"`
	DBMode         string   `json:"db_mode"`
	Module         string   `json:"module"`
	FeaturesDir    string   `json:"features_dir"`
	AllowedModules []string `json:"allowed_modules"`
}

func driver(mode string) string {
	switch mode {
	case DBPostgres:
		return DriverPostgres
	case DBSQLite:
		return DriverSQLite
	case DBSpanner:
		return DriverSpanner
	case DBMongo:
		return DriverMongo
	default:
		return ""
	}
}

func ValidateDBMode(mode string) error {
	if driver(mode) == "" {
		return fmt.Errorf("invalid db_mode %q", mode)
	}
	return nil
}

func DefaultAllowedModules(mode string) []string {
	if module := driver(mode); module != "" {
		return []string{module}
	}
	return nil
}

// DriverFamily maps a db_mode to its official driver module root path.
type DriverFamily struct {
	Mode string
	Path string
}

// OfficialDriverFamilies lists each supported db_mode and its official driver root.
func OfficialDriverFamilies() []DriverFamily {
	return []DriverFamily{
		{Mode: DBPostgres, Path: "github.com/jackc/pgx"},
		{Mode: DBSQLite, Path: DriverSQLite},
		{Mode: DBSpanner, Path: DriverSpanner},
		{Mode: DBMongo, Path: "go.mongodb.org/mongo-driver"},
	}
}

var featureNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)

// ValidateFeatureName checks that name is a non-reserved strict snake_case Go package name.
func ValidateFeatureName(name string) error {
	if len(name) > 64 || !featureNamePattern.MatchString(name) || token.Lookup(name).IsKeyword() {
		return fmt.Errorf("invalid feature name %q: expected strict snake_case and a non-keyword", name)
	}
	if slices.Contains([]string{"init", "main", "internal", "testdata"}, name) {
		return fmt.Errorf("invalid feature name %q: reserved directory name", name)
	}
	return nil
}

// OtherDBDrivers lists official driver modules for modes other than mode.
func OtherDBDrivers(mode string) []string {
	var modules []string
	for _, candidate := range []string{DBPostgres, DBSQLite, DBSpanner, DBMongo} {
		if mode != candidate {
			modules = append(modules, driver(candidate))
		}
	}
	return modules
}

func (c Config) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported version %d", c.Version)
	}
	if err := ValidateDBMode(c.DBMode); err != nil {
		return err
	}
	if c.Module == "" {
		return errors.New("module is required")
	}
	if err := fssafe.ValidateRelativePath(c.FeaturesDir); err != nil {
		return fmt.Errorf("features_dir: %w", err)
	}
	if c.AllowedModules == nil {
		return errors.New("allowed_modules must be an array")
	}
	return nil
}

// Parse decodes and validates one configuration, defaulting an omitted features_dir.
func Parse(r io.Reader) (Config, error) {
	c := Config{}
	input := struct {
		*Config
		FeaturesDir json.RawMessage `json:"features_dir"`
	}{Config: &c}
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return Config{}, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			err = errors.New("unexpected JSON after configuration")
		}
		return Config{}, err
	}
	if input.FeaturesDir == nil {
		c.FeaturesDir = DefaultFeaturesDir
	} else if err := json.Unmarshal(input.FeaturesDir, &c.FeaturesDir); err != nil {
		return Config{}, fmt.Errorf("features_dir: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func Read(root string) (Config, error) {
	data, err := fssafe.ReadFile(root, Filename)
	if err != nil {
		return Config{}, err
	}
	return Parse(bytes.NewReader(data))
}

func Write(root string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fssafe.WriteFileLF(root, Filename, append(data, '\n'), 0o644)
}

// ReadProject locates the enclosing project and reads its settings.
func ReadProject(startDir string) (string, Config, error) {
	root, err := fssafe.FindProjectRoot(startDir)
	if err != nil {
		return "", Config{}, err
	}
	cfg, err := Read(root)
	if err != nil {
		return "", Config{}, fmt.Errorf("read %s: %w", Filename, err)
	}
	return root, cfg, nil
}

// DBBinding describes the database dependency in generated Go code.
type DBBinding struct {
	ImportPath string
	Parameter  string
	Type       string
}

func BindingForDB(mode, module string) (DBBinding, error) {
	switch mode {
	case DBPostgres, DBSQLite:
		return DBBinding{module + "/internal/db", "q", "*db.Queries"}, nil
	case DBSpanner:
		return DBBinding{DriverSpanner, "client", "*spanner.Client"}, nil
	case DBMongo:
		return DBBinding{DriverMongo + "/mongo", "database", "*mongo.Database"}, nil
	default:
		return DBBinding{}, ValidateDBMode(mode)
	}
}
