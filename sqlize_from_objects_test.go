package sqlize_test

import "testing"

func TestFromObjects(t *testing.T) {
	hotel := hotelModel()

	tests := []struct {
		name    string
		dialect dialect
		comment bool
		models  []any
		up      string
		table   string
	}{
		{"person", dialectMySQL, false, []any{person{}}, "mysql/person.up.sql", "person"},
		{"hotel", dialectMySQL, false, []any{hotel}, "mysql/hotel.up.sql", "hotel"},
		{"city", dialectMySQL, true, []any{city{}}, "mysql/city.comment.up.sql", "city"},
		{"orders", dialectMySQL, true, []any{order{}}, "mysql/orders.up.sql", "orders"},
		{"orders", dialectPostgres, true, []any{order{}}, "postgres/orders.up.sql", "orders"},
		{"person", dialectSQLite, false, []any{person{}}, "sqlite/person.up.sql", "person"},
		{"person", dialectSQLServer, false, []any{person{}}, "mysql/person.up.sql", "person"},
	}

	for _, tt := range tests {
		t.Run(caseName(tt.dialect, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: tt.dialect, comment: tt.comment})
			assertNoError(t, "FromObjects()", s.FromObjects(tt.models...))
			assertMigration(t, s, fixture(t, tt.up), tt.table)
		})
	}
}
