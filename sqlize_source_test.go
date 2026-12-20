package sqlize_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/sunary/sqlize"
)

func TestFromSQLPath(t *testing.T) {
	s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
	assertNoError(t, "FromSQLPath()", s.FromSQLPath(filepath.Join("testdata", "mysql", "person.up.sql")))
	assertMigration(t, s, fixture(t, "mysql/person.up.sql"), "person")
}

func TestFromDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "schema.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(fixture(t, "sqlite/person.up.sql")); err != nil {
		t.Fatal(err)
	}

	s := sqlize.NewSqlize(sqlize.WithSqlite())
	assertNoError(t, "FromDatabase()", s.FromDatabase(db))
	assertSQL(t, "StringUp()", s.StringUp(), fixture(t, "sqlite/person.up.sql"))
}
