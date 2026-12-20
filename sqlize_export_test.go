package sqlize_test

import "testing"

func TestMermaidJS(t *testing.T) {
	hotel := hotelModel()

	tests := []struct {
		name   string
		models []any
		tables []string
		erd    string
	}{
		{"person", []any{person{}}, []string{"person"}, "mysql/person.erd"},
		{"hotel", []any{hotel}, []string{"hotel"}, "mysql/hotel.erd"},
		{"orders", []any{order{}, user{}}, []string{"orders", "user"}, "mysql/orders.erd"},
	}

	for _, tt := range tests {
		t.Run(caseName(dialectMySQL, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
			assertNoError(t, "FromObjects()", s.FromObjects(tt.models...))

			erd := fixture(t, tt.erd)
			assertText(t, "MermaidJsErd()", s.MermaidJsErd(tt.tables...), erd)
			assertLiveERD(t, s.MermaidJsLive(tt.tables...), s.MermaidJsErd(tt.tables...))
		})
	}
}

func TestAvroSchema(t *testing.T) {
	hotel := hotelModel()

	tests := []struct {
		name  string
		model any
		table string
		want  string
	}{
		{"person", person{}, "person", "mysql/person.avro.json"},
		{"hotel", hotel, "hotel", "mysql/hotel.avro.json"},
		{"city", city{}, "city", "mysql/city.avro.json"},
	}

	for _, tt := range tests {
		t.Run(caseName(dialectMySQL, tt.name), func(t *testing.T) {
			s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
			assertNoError(t, "FromObjects()", s.FromObjects(tt.model))

			got := s.AvroSchema(tt.table)
			if len(got) != 1 {
				t.Fatalf("AvroSchema() got %d schemas, expected 1", len(got))
			}
			assertJSON(t, "AvroSchema()", got[0], fixture(t, tt.want))
		})
	}
}
