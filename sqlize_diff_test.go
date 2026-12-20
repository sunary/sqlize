package sqlize_test

import (
	"testing"

	"github.com/sunary/sqlize"
)

func TestDiff(t *testing.T) {
	hotel := hotelModel()

	tests := []struct {
		name  string
		model any
		old   string
		up    string
		down  string
	}{
		{"person", person{}, "mysql/person.schema.sql", "mysql/person.diff.up.sql", "mysql/person.diff.down.sql"},
		{"hotel", hotel, "mysql/hotel.schema.sql", "mysql/hotel.diff.up.sql", "mysql/hotel.diff.down.sql"},
		{"city", city{}, "mysql/city.schema.sql", "mysql/city.diff.up.sql", "mysql/city.diff.down.sql"},
		{"movie", movie{}, "mysql/movie.schema.sql", "mysql/movie.diff.up.sql", "mysql/movie.diff.down.sql"},
	}

	for _, tt := range tests {
		t.Run(caseName(dialectMySQL, tt.name), func(t *testing.T) {
			latest := newSqlize(t, sqlizeCase{dialect: dialectMySQL, lowercase: true})
			assertNoError(t, "FromObjects()", latest.FromObjects(tt.model))

			current := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
			assertNoError(t, "FromString()", current.FromString(fixture(t, tt.old)))

			assertNoError(t, "Diff()", latest.Diff(*current))
			assertSQL(t, "StringUp()", latest.StringUp(), fixture(t, tt.up))
			assertSQL(t, "StringDown()", latest.StringDown(), fixture(t, tt.down))
		})
	}

	t.Run("dialect mismatch", func(t *testing.T) {
		latest := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
		assertNoError(t, "FromObjects()", latest.FromObjects(person{}))

		current := newSqlize(t, sqlizeCase{dialect: dialectPostgres})
		assertNoError(t, "FromObjects()", current.FromObjects(person{}))

		if err := latest.Diff(*current); err != sqlize.ErrDialectMismatch {
			t.Fatalf("Diff() error = %v, expected %v", err, sqlize.ErrDialectMismatch)
		}
	})
}
