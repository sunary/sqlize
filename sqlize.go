package sqlize

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/pingcap/tidb/pkg/parser/test_driver"
	"github.com/sunary/sqlize/element"
	"github.com/sunary/sqlize/export/avro"
	"github.com/sunary/sqlize/export/mermaidjs"
	"github.com/sunary/sqlize/inspect"
	"github.com/sunary/sqlize/sqlbuilder"
	"github.com/sunary/sqlize/sqlparser"
	"github.com/sunary/sqlize/sqltemplates"
	"github.com/sunary/sqlize/utils"
)

const (
	genDescription = "/* generate by sqlize */\n\n"
	emptyMigration = "/* empty */"
)

// ErrDialectMismatch is returned when Diff is called with two different SQL dialects.
var ErrDialectMismatch = errors.New("unable to diff between two distinct dialects")

// ErrBaselineExists is returned when Baseline is called on a folder that already has migrations.
var ErrBaselineExists = errors.New("migration folder already has migrations")

// Sqlize ...
type Sqlize struct {
	migrationFolder     string
	migrationUpSuffix   string
	migrationDownSuffix string
	migrationTable      string
	goose               bool
	dialect             sqltemplates.SqlDialect
	lowercase           bool
	pluralTableName     bool
	sqlBuilder          *sqlbuilder.SqlBuilder
	parser              *sqlparser.Parser
	checksum            int64
	checksumReady       bool
}

// NewSqlize ...
func NewSqlize(opts ...SqlizeOption) *Sqlize {
	o := sqlizeOptions{
		migrationFolder:     utils.DefaultMigrationFolder,
		migrationUpSuffix:   utils.DefaultMigrationUpSuffix,
		migrationDownSuffix: utils.DefaultMigrationDownSuffix,
		migrationTable:      utils.DefaultMigrationTable,

		dialect:          sqltemplates.MysqlDialect,
		lowercase:        false,
		sqlTag:           sqlbuilder.SqlTagDefault,
		pluralTableName:  false,
		generateComment:  false,
		ignoreFieldOrder: false,
	}
	for i := range opts {
		opts[i].apply(&o)
	}

	opt := []sqlbuilder.SqlBuilderOption{sqlbuilder.WithSqlTag(o.sqlTag), sqlbuilder.WithDialect(o.dialect)}

	if o.lowercase {
		opt = append(opt, sqlbuilder.WithSqlLowercase())
	}

	if o.generateComment {
		opt = append(opt, sqlbuilder.WithCommentGenerate())
	}

	if o.pluralTableName {
		opt = append(opt, sqlbuilder.WithPluralTableName())
	}

	sb := sqlbuilder.NewSqlBuilder(opt...)

	return &Sqlize{
		migrationFolder:     o.migrationFolder,
		migrationUpSuffix:   o.migrationUpSuffix,
		migrationDownSuffix: o.migrationDownSuffix,
		migrationTable:      o.migrationTable,
		goose:               o.goose,
		dialect:             o.dialect,
		lowercase:           o.lowercase,
		pluralTableName:     o.pluralTableName,
		sqlBuilder:          sb,
		parser:              sqlparser.NewParser(o.dialect, o.lowercase, o.ignoreFieldOrder),
	}
}

// FromObjects load from objects
func (s *Sqlize) FromObjects(objs ...interface{}) error {
	m := map[string]string{}
	for i := range objs {
		ob, tb := s.sqlBuilder.GetTableName(objs[i])
		m[ob] = tb
	}

	s.sqlBuilder.MappingTables(m)

	for i := range objs {
		if err := s.FromString(s.sqlBuilder.AddTable(objs[i])); err != nil {
			return err
		}
	}

	return nil
}

// FromString load migration from sql
func (s *Sqlize) FromString(sql string) error {
	if err := s.parser.Parser(sql); err != nil {
		return err
	}
	s.rememberChecksum()
	return nil
}

// FromMigrationFolder load migration from folder `migrations`
func (s *Sqlize) FromMigrationFolder() error {
	files, err := s.migrationFiles()
	if err != nil {
		return err
	}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		sql := string(content)
		if utils.IsGooseFile(file) {
			sql = utils.GooseUpSQL(sql)
		}
		if err := s.FromString(sql); err != nil {
			return err
		}
	}

	s.parser.ForgetTable(s.migrationTable)
	s.rememberChecksum()
	return nil
}

func (s Sqlize) migrationFiles() ([]string, error) {
	files, err := utils.ListPath(s.migrationFolder, s.migrationUpSuffix)
	if err != nil {
		return nil, err
	}
	if len(files) > 0 {
		return files, nil
	}
	return utils.ListGoosePath(s.migrationFolder)
}

// FromSQLPath load schema from a SQL file or a folder of .sql files.
func (s *Sqlize) FromSQLPath(path string) error {
	files, err := sqlFiles(path)
	if err != nil {
		return err
	}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err := s.FromString(string(content)); err != nil {
			return err
		}
	}

	s.parser.ForgetTable(s.migrationTable)
	s.rememberChecksum()
	return nil
}

// FromDatabase load schema from a live database.
func (s *Sqlize) FromDatabase(db *sql.DB) error {
	stmts, err := inspect.SchemaSQL(context.Background(), db, s.dialect)
	if err != nil {
		return err
	}

	for _, stmt := range stmts {
		if err := s.FromString(stmt); err != nil {
			return err
		}
	}

	s.parser.ForgetTable(s.migrationTable)
	s.rememberChecksum()
	return nil
}

// DatabaseVersion reads the applied migration version from a live database.
func (s Sqlize) DatabaseVersion(db *sql.DB) (MigrationVersion, error) {
	version, dirty, err := inspect.Version(context.Background(), db, s.dialect, s.migrationTable)
	if err != nil {
		return MigrationVersion{}, err
	}
	return MigrationVersion{Version: version, Dirty: dirty}, nil
}

func sqlFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if strings.HasSuffix(name, ".down.sql") {
			continue
		}
		if strings.HasSuffix(name, ".sql") {
			files = append(files, filepath.Join(path, name))
		}
	}
	sort.Strings(files)
	return files, nil
}

// HashValue returns the current schema checksum.
func (s Sqlize) HashValue() int64 {
	return s.parser.HashValue()
}

func (s *Sqlize) rememberChecksum() {
	s.checksum = s.parser.HashValue()
	s.checksumReady = true
}

// Diff differ between 2 migrations
func (s Sqlize) Diff(old Sqlize) error {
	if s.dialect != old.dialect {
		return ErrDialectMismatch
	}

	s.parser.Diff(*old.parser)
	return nil
}

// Plan returns structured schema changes before SQL is rendered or written.
func (s Sqlize) Plan() element.Plan {
	return s.parser.Plan()
}

// StringUp migration up
func (s Sqlize) StringUp() string {
	return s.Plan().UpSQL()
}

// StringUpWithVersion migration up with version
func (s Sqlize) StringUpWithVersion(ver int64, dirty bool) string {
	return s.StringUp() + "\n" + s.migrationUpVersion(ver, dirty)
}

// StringDown migration down
func (s Sqlize) StringDown() string {
	return s.Plan().DownSQL()
}

// StringDownWithVersion migration down with version
func (s Sqlize) StringDownWithVersion(ver int64) string {
	return s.StringDown() + "\n" + s.migrationDownVersion(ver)
}

func (s Sqlize) writeFiles(name, migUp, migDown string) error {
	return s.writeFilesWithVersion(name, 0, migUp, migDown)
}

func (s Sqlize) writeFilesWithVersion(name string, ver int64, migUp, migDown string) error {
	if migUp == "" && migDown == "" {
		return nil
	}

	if migUp == "" {
		migUp = emptyMigration
	}

	if migDown == "" {
		migDown = emptyMigration
	}

	fileName := utils.MigrationFileNameWithVersion(ver, name)
	header := s.migrationHeader(ver)

	if s.goose {
		filePath := filepath.Join(s.migrationFolder, fileName+".sql")
		return os.WriteFile(filePath, []byte(header+utils.GooseFile(migUp, migDown)), 0644)
	}

	filePath := filepath.Join(s.migrationFolder, fileName+s.migrationUpSuffix)
	err := os.WriteFile(filePath, []byte(header+migUp), 0644)
	if err != nil {
		return err
	}

	if s.migrationDownSuffix != "" && s.migrationDownSuffix != s.migrationUpSuffix {
		filePath := filepath.Join(s.migrationFolder, fileName+s.migrationDownSuffix)
		err := os.WriteFile(filePath, []byte(header+migDown), 0644)
		if err != nil {
			return err
		}
	}

	return nil
}

// WriteFiles create migration files
func (s Sqlize) WriteFiles(name string) error {
	plan := s.Plan()
	return s.writeFiles(name, plan.UpSQL(), plan.DownSQL())
}

// WriteFilesVersion create migration version only
func (s Sqlize) WriteFilesVersion(name string, ver int64, dirty bool) error {
	return s.writeFilesWithVersion(name, ver,
		s.migrationUpVersion(ver, dirty),
		s.migrationDownVersion(ver))
}

// WriteFilesWithVersion create migration files with version
func (s Sqlize) WriteFilesWithVersion(name string, ver int64, dirty bool) error {
	plan := s.Plan()
	up, down := plan.UpSQL(), plan.DownSQL()
	if !s.goose {
		up += "\n\n" + s.migrationUpVersion(ver, dirty)
		down += "\n\n" + s.migrationDownVersion(ver)
	}
	return s.writeFilesWithVersion(name, ver, up, down)
}

// WriteMigration writes the next sequential version and records the schema checksum.
func (s Sqlize) WriteMigration(name string) error {
	return s.WriteFilesWithVersion(name, s.NextVersion(), false)
}

// Baseline snapshots a live database into the first migration.
func (s *Sqlize) Baseline(db *sql.DB, name string) error {
	if name == "" {
		name = "baseline"
	}
	if err := os.MkdirAll(s.migrationFolder, 0755); err != nil {
		return err
	}

	files, err := s.migrationFiles()
	if err != nil {
		return err
	}
	if len(files) > 0 {
		return ErrBaselineExists
	}

	if err := s.FromDatabase(db); err != nil {
		return err
	}
	return s.WriteFilesWithVersion(name, 1, false)
}

func (s Sqlize) migrationUpVersion(ver int64, dirty bool) string {
	tmp := sqltemplates.NewSql(s.dialect, s.lowercase)
	if ver == 0 {
		return fmt.Sprintf(tmp.CreateTableMigration(), s.migrationTable)
	}

	return fmt.Sprintf(tmp.InsertMigrationVersion(), s.migrationTable, s.migrationTable, ver, dirty)
}

func (s Sqlize) migrationDownVersion(ver int64) string {
	tmp := sqltemplates.NewSql(s.dialect, s.lowercase)
	if ver == 0 {
		return fmt.Sprintf(tmp.DropTableMigration(), s.migrationTable)
	}

	return fmt.Sprintf(tmp.RollbackMigrationVersion(), s.migrationTable)
}

func (s Sqlize) selectTable(needTables ...string) []element.Table {
	tables := make([]element.Table, 0, len(needTables))

	for i := range s.parser.Migration.Tables {
		if len(needTables) == 0 || utils.ContainStr(needTables, s.parser.Migration.Tables[i].Name) {
			tables = append(tables, s.parser.Migration.Tables[i])
		}
	}

	return tables
}

// MermaidJsErd export MermaidJs ERD
func (s Sqlize) MermaidJsErd(needTables ...string) string {
	mm := mermaidjs.NewMermaidJs(s.selectTable(needTables...))
	return mm.String()
}

// MermaidJsLive export MermaidJs Live
func (s Sqlize) MermaidJsLive(needTables ...string) string {
	mm := mermaidjs.NewMermaidJs(s.selectTable(needTables...))
	return mm.Live()
}

// AvroSchema export avro schema, support mysql only
func (s Sqlize) AvroSchema(needTables ...string) []string {
	if s.dialect != sqltemplates.MysqlDialect {
		return nil
	}

	tables := s.selectTable(needTables...)
	schemas := make([]string, 0, len(tables))
	for i := range tables {
		record := avro.NewAvroSchema(tables[i])
		jsonData, _ := json.Marshal(record)
		schemas = append(schemas, string(jsonData))
	}

	return schemas
}
