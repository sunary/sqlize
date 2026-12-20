package sqlize_test

import "testing"

func TestFromString(t *testing.T) {
	tests := []struct {
		name    string
		dialect dialect
		sql     func(t *testing.T) string
		up      string
		table   string
	}{
		{
			name:    "person",
			dialect: dialectMySQL,
			sql:     func(t *testing.T) string { return fixture(t, "mysql/person.up.sql") },
			up:      "mysql/person.up.sql",
			table:   "person",
		},
		{
			name:    "hotel",
			dialect: dialectMySQL,
			sql: func(t *testing.T) string {
				return fixture(t, "mysql/hotel.schema.sql") + "\n" + fixture(t, "mysql/hotel.diff.up.sql")
			},
			up:    "mysql/hotel.up.sql",
			table: "hotel",
		},
		{
			name:    "one table",
			dialect: dialectSQLite,
			sql:     func(t *testing.T) string { return fixture(t, "sqlite/one_table.sql") },
			up:      "sqlite/one_table.up.sql",
			table:   `"table_with_all_types"`,
		},
		{
			name:    "two tables",
			dialect: dialectSQLite,
			sql:     func(t *testing.T) string { return fixture(t, "sqlite/two_tables.sql") },
			up:      "sqlite/two_tables.up.sql",
			table:   `"table_a"`,
		},
	}

	for _, tt := range tests {
		t.Run(caseName(tt.dialect, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: tt.dialect})
			assertNoError(t, "FromString()", s.FromString(tt.sql(t)))
			assertMigration(t, s, fixture(t, tt.up), tt.table)
		})
	}
}
