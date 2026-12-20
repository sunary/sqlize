package sqlize_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrationFiles(t *testing.T) {
	t.Run(caseName(dialectMySQL, "missing folder"), func(t *testing.T) {
		s := newSqlize(t, sqlizeCase{
			dialect:         dialectMySQL,
			migrationFolder: filepath.Join(t.TempDir(), "missing"),
		})
		if err := s.FromMigrationFolder(); err == nil {
			t.Fatal("FromMigrationFolder() expected error")
		}
	})

	t.Run(caseName(dialectMySQL, "write and load"), func(t *testing.T) {
		dir := t.TempDir()
		writer := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromObjects()", writer.FromObjects(person{}))
		if err := writer.WriteFiles("person"); err != nil {
			t.Fatalf("WriteFiles() error = %v", err)
		}

		var up, down string
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Fatalf("WriteFiles() wrote %d files, expected 2", len(entries))
		}
		for _, entry := range entries {
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case strings.HasSuffix(entry.Name(), ".up.sql"):
				up = string(data)
			case strings.HasSuffix(entry.Name(), ".down.sql"):
				down = string(data)
			}
		}
		assertSQL(t, "up file", up, "/* generate by sqlize */\n"+fixture(t, "mysql/person.up.sql"))
		assertSQL(t, "down file", down, "/* generate by sqlize */\n"+dropTable("person"))

		loader := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: dir})
		assertNoError(t, "FromMigrationFolder()", loader.FromMigrationFolder())
		assertMigration(t, loader, fixture(t, "mysql/person.up.sql"), "person")
	})

	t.Run(caseName(dialectMySQL, "read only folder"), func(t *testing.T) {
		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL, migrationFolder: "/"})
		assertNoError(t, "FromObjects()", s.FromObjects(person{}))
		if err := s.WriteFiles("person"); err == nil {
			t.Fatal("WriteFiles() expected error for read-only folder")
		}
	})
}
