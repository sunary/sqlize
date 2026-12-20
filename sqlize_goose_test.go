package sqlize_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunary/sqlize"
)

func TestGooseLayout(t *testing.T) {
	dir := t.TempDir()
	writer := sqlize.NewSqlize(
		sqlize.WithMysql(),
		sqlize.WithGoose(),
		sqlize.WithMigrationFolder(dir),
	)
	assertNoError(t, "FromObjects()", writer.FromObjects(person{}))
	if err := writer.WriteMigration("person"); err != nil {
		t.Fatalf("WriteMigration() error = %v", err)
	}

	path := filepath.Join(dir, "000001_person.sql")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "-- +goose Up") || !strings.Contains(content, "-- +goose Down") {
		t.Fatalf("goose file missing annotations:\n%s", content)
	}
	if strings.Contains(content, "schema_migrations") {
		t.Fatalf("goose file should leave version tracking to goose:\n%s", content)
	}

	loader := sqlize.NewSqlize(sqlize.WithMysql(), sqlize.WithMigrationFolder(dir))
	assertNoError(t, "FromMigrationFolder()", loader.FromMigrationFolder())
	assertMigration(t, loader, fixture(t, "mysql/person.up.sql"), "person")
	assertNoError(t, "DetectDrift()", loader.DetectDrift())
}
