package sqlize_test

import "testing"

func TestFromString(t *testing.T) {
	tests := []struct {
		name    string
		dialect dialect
		sql     func(t *testing.T) string
		up      string
		down    string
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
			down:    "sqlite/two_tables.down.sql",
		},
		{
			name:    "person",
			dialect: dialectSQLServer,
			sql:     func(t *testing.T) string { return fixture(t, "sqlserver/person.tsql.sql") },
			up:      "sqlserver/person.up.sql",
			table:   "person",
		},
	}

	for _, tt := range tests {
		t.Run(caseName(tt.dialect, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: tt.dialect})
			assertNoError(t, "FromString()", s.FromString(tt.sql(t)))
			if tt.down != "" {
				assertSQL(t, "StringUp()", s.StringUp(), fixture(t, tt.up))
				assertSQL(t, "StringDown()", s.StringDown(), fixture(t, tt.down))
				return
			}
			assertMigration(t, s, fixture(t, tt.up), tt.table)
		})
	}
}
