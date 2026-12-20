package sqlize_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunary/sqlize"
)

func TestMigrationVersion(t *testing.T) {
	tests := []struct {
		name    string
		dialect dialect
		models  []any
		input   string
		schema  string
		table   string
		version int64
	}{
		{"person v0", dialectMySQL, []any{person{}}, "", "mysql/person.up.sql", "person", 0},
		{"person v1", dialectMySQL, []any{person{}}, "", "mysql/person.up.sql", "person", 1},
		{"one table v0", dialectSQLite, nil, "sqlite/one_table.sql", "sqlite/one_table.up.sql", `"table_with_all_types"`, 0},
	}

	for _, tt := range tests {
		t.Run(caseName(tt.dialect, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: tt.dialect, migrationFolder: t.TempDir()})
			if tt.input != "" {
				assertNoError(t, "FromString()", s.FromString(fixture(t, tt.input)))
			} else {
				assertNoError(t, "FromObjects()", s.FromObjects(tt.models...))
			}

			schemaUp := fixture(t, tt.schema)
			assertSQL(t, "StringUpWithVersion()", s.StringUpWithVersion(tt.version, false), schemaUp+"\n"+versionUpSQL(tt.version, false))
			assertSQL(t, "StringDownWithVersion()", s.StringDownWithVersion(tt.version), dropTable(tt.table)+"\n"+versionDownSQL(tt.version))

			if err := s.WriteFilesWithVersion(tt.name, tt.version, false); err != nil {
				t.Errorf("WriteFilesWithVersion() error = %v", err)
			}
		})
	}
}

func TestSequentialVersioning(t *testing.T) {
	t.Run(caseName(dialectMySQL, "next version starts at 1"), func(t *testing.T) {
		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: t.TempDir()})
		if got := s.NextVersion(); got != 1 {
			t.Fatalf("NextVersion() = %d, expected 1", got)
		}
	})

	t.Run(caseName(dialectMySQL, "write sequential version and checksum"), func(t *testing.T) {
		dir := t.TempDir()
		writer := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromObjects()", writer.FromObjects(person{}))
		checksum := writer.Checksum()

		if err := writer.WriteMigration("person"); err != nil {
			t.Fatalf("WriteMigration() error = %v", err)
		}

		upName := findMigrationFile(t, dir, ".up.sql")
		if !strings.HasPrefix(upName, "000001_person") {
			t.Fatalf("migration file = %s, expected sequential prefix 000001_person", upName)
		}

		up := readFile(t, filepath.Join(dir, upName))
		if !strings.Contains(up, "/* version: 1 */") {
			t.Fatalf("up file missing version header:\n%s", up)
		}
		if !strings.Contains(up, "/* checksum: ") {
			t.Fatalf("up file missing checksum header:\n%s", up)
		}

		current, err := writer.CurrentVersion()
		assertNoError(t, "CurrentVersion()", err)
		if current.Version != 1 {
			t.Fatalf("CurrentVersion().Version = %d, expected 1", current.Version)
		}
		if current.Checksum != checksum {
			t.Fatalf("CurrentVersion().Checksum = %d, expected %d", current.Checksum, checksum)
		}
		if got := writer.NextVersion(); got != 2 {
			t.Fatalf("NextVersion() = %d, expected 2", got)
		}

		loader := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromMigrationFolder()", loader.FromMigrationFolder())
		assertMigration(t, loader, fixture(t, "mysql/person.up.sql"), "person")
		if loader.Checksum() != checksum {
			t.Fatalf("replayed Checksum() = %d, expected %d", loader.Checksum(), checksum)
		}
		assertNoError(t, "DetectDrift()", loader.DetectDrift())
	})

	t.Run(caseName(dialectMySQL, "checksum survives diff"), func(t *testing.T) {
		dir := t.TempDir()
		first := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromObjects()", first.FromObjects(person{}))
		if err := first.WriteMigration("person"); err != nil {
			t.Fatalf("WriteMigration() error = %v", err)
		}

		latest := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir, lowercase: true})
		assertNoError(t, "FromObjects()", latest.FromObjects(person{}))
		want := latest.Checksum()

		current := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromMigrationFolder()", current.FromMigrationFolder())
		assertNoError(t, "Diff()", latest.Diff(*current))
		if latest.Checksum() != want {
			t.Fatalf("Checksum() after Diff = %d, expected %d", latest.Checksum(), want)
		}
	})

	t.Run(caseName(dialectMySQL, "detects checksum drift"), func(t *testing.T) {
		dir := t.TempDir()
		writer := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromObjects()", writer.FromObjects(person{}))
		if err := writer.WriteMigration("person"); err != nil {
			t.Fatalf("WriteMigration() error = %v", err)
		}

		upPath := filepath.Join(dir, findMigrationFile(t, dir, ".up.sql"))
		up := readFile(t, upPath)
		up = strings.Replace(up, "varchar(64)", "varchar(32)", 1)
		if err := os.WriteFile(upPath, []byte(up), 0644); err != nil {
			t.Fatal(err)
		}

		loader := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		err := loader.DetectDrift()
		if !errors.Is(err, sqlize.ErrSchemaDrift) {
			t.Fatalf("DetectDrift() error = %v, expected %v", err, sqlize.ErrSchemaDrift)
		}
	})

	t.Run(caseName(dialectMySQL, "legacy files skip missing checksum"), func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "20240101120000_person.up.sql"), []byte(fixture(t, "mysql/person.up.sql")), 0644); err != nil {
			t.Fatal(err)
		}

		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		if got := s.NextVersion(); got != 1 {
			t.Fatalf("NextVersion() = %d, expected 1 for timestamp folder", got)
		}
		assertNoError(t, "DetectDrift()", s.DetectDrift())

		assertNoError(t, "FromObjects()", s.FromObjects(person{}))
		if err := s.WriteMigration("person"); err != nil {
			t.Fatalf("WriteMigration() error = %v", err)
		}
		if !hasMigrationPrefix(t, dir, "000001_person") {
			t.Fatal("expected sequential file after timestamp migrations")
		}

		loader := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromMigrationFolder()", loader.FromMigrationFolder())
		assertMigration(t, loader, fixture(t, "mysql/person.up.sql"), "person")
	})
}

func findMigrationFile(t *testing.T, dir, suffix string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), suffix) {
			return entry.Name()
		}
	}
	t.Fatalf("no migration file with suffix %s in %s", suffix, dir)
	return ""
}

func hasMigrationPrefix(t *testing.T, dir, prefix string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			return true
		}
	}
	return false
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
