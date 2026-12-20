package sqlize_test

import "testing"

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
