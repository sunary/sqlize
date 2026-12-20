package sqlize_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/sunary/sqlize"
)

type dialect string

const (
	dialectMySQL     dialect = "mysql"
	dialectPostgres  dialect = "postgres"
	dialectSQLite    dialect = "sqlite"
	dialectSQLServer dialect = "sqlserver"
)

type sqlizeCase struct {
	dialect         dialect
	comment         bool
	lowercase       bool
	migrationFolder string
}

var space = regexp.MustCompile(`\s+`)

func newSqlize(t *testing.T, c sqlizeCase) *sqlize.Sqlize {
	t.Helper()

	opts := []sqlize.SqlizeOption{dialectOption(c.dialect)}
	if c.comment {
		opts = append(opts, sqlize.WithCommentGenerate())
	}
	if c.lowercase {
		opts = append(opts, sqlize.WithSqlLowercase())
	}
	if c.migrationFolder != "" {
		opts = append(opts, sqlize.WithMigrationFolder(c.migrationFolder))
	}
	return sqlize.NewSqlize(opts...)
}

func dialectOption(d dialect) sqlize.SqlizeOption {
	switch d {
	case dialectPostgres:
		return sqlize.WithPostgresql()
	case dialectSQLite:
		return sqlize.WithSqlite()
	case dialectSQLServer:
		return sqlize.WithSqlserver()
	default:
		return sqlize.WithMysql()
	}
}

func fixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", path))
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return string(data)
}

func dropTable(name string) string {
	return "DROP TABLE IF EXISTS " + name + ";"
}

func versionUpSQL(version int64, dirty bool) string {
	if version == 0 {
		return `CREATE TABLE IF NOT EXISTS schema_migrations (
 version    bigint(20) PRIMARY KEY,
 dirty      BOOLEAN
);`
	}
	return fmt.Sprintf("DELETE FROM schema_migrations LIMIT 1;\nINSERT INTO schema_migrations (version, dirty) VALUES (%d, %t);", version, dirty)
}

func versionDownSQL(version int64) string {
	if version == 0 {
		return "DROP TABLE IF EXISTS schema_migrations;"
	}
	return "DELETE FROM schema_migrations LIMIT 1;"
}

func assertNoError(t *testing.T, op string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s error = %v", op, err)
	}
}

func assertSQL(t *testing.T, op, got, want string) {
	t.Helper()
	if normSQL(got) != normSQL(want) {
		t.Errorf("%s got =\n%s\nexpected =\n%s", op, got, want)
	}
}

func assertText(t *testing.T, op, got, want string) {
	t.Helper()
	if strings.TrimSpace(space.ReplaceAllString(got, " ")) != strings.TrimSpace(space.ReplaceAllString(want, " ")) {
		t.Errorf("%s got =\n%s\nexpected =\n%s", op, got, want)
	}
}

func assertJSON(t *testing.T, op, got, want string) {
	t.Helper()
	var o1, o2 any
	if err := json.Unmarshal([]byte(got), &o1); err != nil {
		t.Fatalf("%s got invalid json: %v", op, err)
	}
	if err := json.Unmarshal([]byte(want), &o2); err != nil {
		t.Fatalf("%s want invalid json: %v", op, err)
	}
	if !reflect.DeepEqual(o1, o2) {
		t.Errorf("%s got =\n%s\nexpected =\n%s", op, got, want)
	}
}

func assertMigration(t *testing.T, s *sqlize.Sqlize, wantUp, table string) {
	t.Helper()
	assertSQL(t, "StringUp()", s.StringUp(), wantUp)
	assertSQL(t, "StringDown()", s.StringDown(), dropTable(table))
}

func assertLiveERD(t *testing.T, live, erd string) {
	t.Helper()
	const prefix = "https://mermaid.ink/img/"
	if !strings.HasPrefix(live, prefix) {
		t.Fatalf("MermaidJsLive() = %s, expected mermaid.ink url", live)
	}
	decoded, err := base64.URLEncoding.DecodeString(strings.TrimPrefix(live, prefix))
	if err != nil {
		t.Fatalf("MermaidJsLive() decode: %v", err)
	}
	assertText(t, "MermaidJsLive()", string(decoded), erd)
}

func normSQL(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, `"`, "")
	return strings.TrimSpace(space.ReplaceAllString(s, " "))
}

func caseName(d dialect, name string) string {
	return string(d) + "/" + name
}
