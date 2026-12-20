package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sunary/sqlize"
	"github.com/sunary/sqlize/element"
	"github.com/sunary/sqlize/utils"
)

type config struct {
	dialect    string
	migrations string
	models     string
	from       string
	to         string
	db         string
	down       bool
	comment    bool
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage())
		return 0
	}

	var err error
	switch args[0] {
	case "diff":
		err = cmdDiff(args[1:], stdout)
	case "plan":
		err = cmdPlan(args[1:], stdout)
	case "generate":
		err = cmdGenerate(args[1:], stdout)
	case "status":
		err = cmdStatus(args[1:], stdout)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func usage() string {
	return `sqlize manages schema migrations from models, SQL, and databases.

Usage:
  sqlize diff --from migrations --to models
  sqlize plan
  sqlize generate add_users_email
  sqlize status --db $DSN

Commands:
  diff       print migration SQL between two sources
  plan       print structured schema changes
  generate   write the next sequential migration files
  status     report version, checksum, pending changes, and drift
`
}

func cmdDiff(args []string, stdout io.Writer) error {
	cfg, err := parseConfig("diff", args, true)
	if err != nil {
		return err
	}
	cfg = inferDialect(cfg)

	latest, _, err := loadDiff(cfg)
	if err != nil {
		return err
	}

	fmt.Fprintln(stdout, strings.TrimSpace(latest.StringUp()))
	if cfg.down {
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, strings.TrimSpace(latest.StringDown()))
	}
	return nil
}

func cmdPlan(args []string, stdout io.Writer) error {
	cfg, err := parseConfig("plan", args, true)
	if err != nil {
		return err
	}
	cfg = inferDialect(cfg)

	latest, _, err := loadDiff(cfg)
	if err != nil {
		return err
	}

	printPlan(stdout, latest.Plan())
	return nil
}

func cmdGenerate(args []string, stdout io.Writer) error {
	cfg, rest, err := parseConfigRest("generate", args, true)
	if err != nil {
		return err
	}
	cfg = inferDialect(cfg)
	if len(rest) != 1 {
		return errors.New("generate requires a migration name")
	}
	name := rest[0]

	if err := os.MkdirAll(cfg.migrations, 0755); err != nil {
		return err
	}

	latest, current, err := loadDiff(cfg)
	if err != nil {
		return err
	}
	if err := current.DetectDrift(); err != nil {
		return err
	}
	if latest.Plan().Empty() {
		fmt.Fprintln(stdout, "no changes")
		return nil
	}

	version := latest.NextVersion()
	if err := latest.WriteFilesWithVersion(name, version, false); err != nil {
		return err
	}

	fmt.Fprintf(stdout, "wrote version %d checksum %d\n", version, latest.Checksum())
	return nil
}

func cmdStatus(args []string, stdout io.Writer) error {
	cfg, err := parseConfig("status", args, false)
	if err != nil {
		return err
	}
	cfg = inferDialect(cfg)

	folder := newSqlize(cfg)
	var current sqlize.MigrationVersion
	if _, statErr := os.Stat(cfg.migrations); statErr == nil {
		var err error
		current, err = folder.CurrentVersion()
		if err != nil {
			return err
		}
	}

	fmt.Fprintf(stdout, "version: %d\n", current.Version)
	fmt.Fprintf(stdout, "checksum: %d\n", current.Checksum)

	if _, statErr := os.Stat(cfg.migrations); statErr == nil {
		if err := folder.FromMigrationFolder(); err != nil {
			return err
		}
		if err := folder.DetectDrift(); err != nil {
			fmt.Fprintf(stdout, "folder_drift: %v\n", err)
			return err
		}
		fmt.Fprintln(stdout, "folder_drift: ok")
	} else {
		fmt.Fprintln(stdout, "folder_drift: missing")
	}

	if modelsPath, ok := resolveModels(cfg.models); ok {
		latest := newSqlize(cfg)
		if err := latest.FromSQLPath(modelsPath); err != nil {
			return err
		}
		migrated := newSqlize(cfg)
		if err := loadMigrations(migrated, cfg.migrations); err != nil {
			return err
		}
		if err := latest.Diff(*migrated); err != nil {
			return err
		}
		plan := latest.Plan()
		if plan.Empty() {
			fmt.Fprintln(stdout, "pending: none")
		} else {
			fmt.Fprintf(stdout, "pending: %d\n", len(plan.Up))
		}
	}

	if cfg.db == "" {
		return nil
	}

	db, dialect, err := openDB(cfg.db, cfg.dialect)
	if err != nil {
		return err
	}
	defer db.Close()
	cfg.dialect = dialect

	live := newSqlize(cfg)
	applied, err := live.DatabaseVersion(db)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "database_version: %d\n", applied.Version)
	fmt.Fprintf(stdout, "database_dirty: %t\n", applied.Dirty)
	if applied.Dirty {
		return errors.New("database migration is dirty")
	}

	if err := live.FromDatabase(db); err != nil {
		return err
	}

	if _, statErr := os.Stat(cfg.migrations); statErr == nil {
		migrated := newSqlize(cfg)
		if err := loadMigrations(migrated, cfg.migrations); err != nil {
			return err
		}
		if err := live.Diff(*migrated); err != nil {
			return err
		}
		if live.Plan().Empty() {
			fmt.Fprintln(stdout, "database_drift: ok")
		} else {
			fmt.Fprintf(stdout, "database_drift: %d changes\n", len(live.Plan().Up))
			return errors.New("database schema does not match migrations")
		}
	}

	return nil
}

func parseConfig(name string, args []string, withSources bool) (config, error) {
	cfg, rest, err := parseConfigRest(name, args, withSources)
	if err != nil {
		return cfg, err
	}
	if len(rest) > 0 {
		return cfg, fmt.Errorf("unexpected arguments: %s", strings.Join(rest, " "))
	}
	return cfg, nil
}

func parseConfigRest(name string, args []string, withSources bool) (config, []string, error) {
	cfg := config{
		dialect:    "mysql",
		migrations: "migrations",
		models:     "models",
		from:       "migrations",
		to:         "models",
	}

	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.dialect, "dialect", cfg.dialect, "mysql, postgres, sqlite, sqlserver")
	fs.StringVar(&cfg.migrations, "migrations", cfg.migrations, "migration folder")
	fs.StringVar(&cfg.models, "models", cfg.models, "desired schema SQL file or folder")
	fs.StringVar(&cfg.db, "db", "", "database DSN")
	fs.BoolVar(&cfg.comment, "comment", false, "generate comments")
	if withSources {
		fs.StringVar(&cfg.from, "from", cfg.from, "current source: migrations, models, db, or a path")
		fs.StringVar(&cfg.to, "to", cfg.to, "desired source: migrations, models, db, or a path")
	}
	if name == "diff" {
		fs.BoolVar(&cfg.down, "down", false, "also print down SQL")
	}

	if err := fs.Parse(reorderFlags(args)); err != nil {
		return cfg, nil, err
	}
	return cfg, fs.Args(), nil
}

func reorderFlags(args []string) []string {
	flags := make([]string, 0, len(args))
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && needsValue(arg) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		rest = append(rest, arg)
	}
	return append(flags, rest...)
}

func needsValue(flagName string) bool {
	switch strings.TrimLeft(flagName, "-") {
	case "dialect", "migrations", "models", "from", "to", "db":
		return true
	default:
		return false
	}
}

func loadDiff(cfg config) (*sqlize.Sqlize, *sqlize.Sqlize, error) {
	latest := newSqlize(cfg)
	if err := loadSource(latest, cfg, cfg.to); err != nil {
		return nil, nil, err
	}

	current := newSqlize(cfg)
	if err := loadSource(current, cfg, cfg.from); err != nil {
		return nil, nil, err
	}
	if err := latest.Diff(*current); err != nil {
		return nil, nil, err
	}
	return latest, current, nil
}

func loadSource(s *sqlize.Sqlize, cfg config, source string) error {
	switch source {
	case "migrations":
		return loadMigrations(s, cfg.migrations)
	case "models":
		path, ok := resolveModels(cfg.models)
		if !ok {
			return fmt.Errorf("models source not found: %s", cfg.models)
		}
		return s.FromSQLPath(path)
	case "db", "database":
		if cfg.db == "" {
			return errors.New("db source requires --db")
		}
		db, _, err := openDB(cfg.db, cfg.dialect)
		if err != nil {
			return err
		}
		defer db.Close()
		return s.FromDatabase(db)
	default:
		info, err := os.Stat(source)
		if err != nil {
			return err
		}
		if info.IsDir() && hasMigrationFiles(source) {
			return loadMigrations(s, source)
		}
		return s.FromSQLPath(source)
	}
}

func loadMigrations(s *sqlize.Sqlize, folder string) error {
	if _, err := os.Stat(folder); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return s.FromMigrationFolder()
}

func resolveModels(path string) (string, bool) {
	if path == "" {
		path = "models"
	}
	if _, err := os.Stat(path); err == nil {
		return path, true
	}
	if path == "models" {
		for _, candidate := range []string{"schema.sql", "models.sql"} {
			if _, err := os.Stat(candidate); err == nil {
				return candidate, true
			}
		}
	}
	return "", false
}

func hasMigrationFiles(path string) bool {
	files, err := utils.ListPath(path, ".up.sql")
	return err == nil && len(files) > 0
}

func newSqlize(cfg config) *sqlize.Sqlize {
	opts := []sqlize.SqlizeOption{
		sqlize.WithMigrationFolder(cfg.migrations),
		dialectOption(cfg.dialect),
	}
	if cfg.comment {
		opts = append(opts, sqlize.WithCommentGenerate())
	}
	return sqlize.NewSqlize(opts...)
}

func inferDialect(cfg config) config {
	if cfg.db == "" {
		return cfg
	}
	_, dialect, _ := driverFor(cfg.db, cfg.dialect)
	if dialect != "" {
		cfg.dialect = dialect
	}
	return cfg
}

func dialectOption(dialect string) sqlize.SqlizeOption {
	switch strings.ToLower(dialect) {
	case "postgres", "postgresql":
		return sqlize.WithPostgresql()
	case "sqlite", "sqlite3":
		return sqlize.WithSqlite()
	case "sqlserver", "mssql":
		return sqlize.WithSqlserver()
	default:
		return sqlize.WithMysql()
	}
}

func printPlan(stdout io.Writer, plan element.Plan) {
	if plan.Empty() {
		fmt.Fprintln(stdout, "no changes")
		return
	}
	fmt.Fprintln(stdout, "up:")
	for _, change := range plan.Up {
		fmt.Fprintf(stdout, "  %s\n", formatChange(change))
	}
	fmt.Fprintln(stdout, "down:")
	for _, change := range plan.Down {
		fmt.Fprintf(stdout, "  %s\n", formatChange(change))
	}
}

func formatChange(change element.Change) string {
	parts := []string{string(change.Kind)}
	if change.Table != "" {
		parts = append(parts, change.Table)
	}
	if change.Name != "" && change.Name != change.Table {
		parts = append(parts, change.Name)
	}
	if change.OldName != "" {
		parts = append(parts, "from", change.OldName)
	}
	return strings.Join(parts, " ")
}

func openDB(dsn, dialect string) (*sql.DB, string, error) {
	driver, inferred, normalized := driverFor(dsn, dialect)
	db, err := sql.Open(driver, normalized)
	if err != nil {
		return nil, "", err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, "", err
	}
	return db, inferred, nil
}

func driverFor(dsn, dialect string) (driver, inferred, normalized string) {
	normalized = dsn
	inferred = strings.ToLower(dialect)
	switch {
	case strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://"):
		return "postgres", "postgres", dsn
	case strings.HasPrefix(dsn, "mysql://"):
		return "mysql", "mysql", strings.TrimPrefix(dsn, "mysql://")
	case strings.Contains(dsn, "@tcp(") || strings.Contains(dsn, "@unix("):
		return "mysql", "mysql", dsn
	case strings.HasPrefix(dsn, "sqlite://"):
		return "sqlite", "sqlite", strings.TrimPrefix(dsn, "sqlite://")
	case strings.HasPrefix(dsn, "file:") || strings.HasSuffix(dsn, ".db") || strings.HasSuffix(dsn, ".sqlite"):
		return "sqlite", "sqlite", dsn
	case strings.HasPrefix(dsn, "sqlserver://"):
		return "sqlserver", "sqlserver", dsn
	}

	switch inferred {
	case "postgres", "postgresql":
		return "postgres", "postgres", dsn
	case "sqlite", "sqlite3":
		return "sqlite", "sqlite", dsn
	case "sqlserver", "mssql":
		return "sqlserver", "sqlserver", dsn
	default:
		return "mysql", "mysql", dsn
	}
}
