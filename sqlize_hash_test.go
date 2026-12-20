package sqlize_test

import "testing"

func TestHashValue(t *testing.T) {
	hashOf := func(t *testing.T, model any) int64 {
		t.Helper()
		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
		assertNoError(t, "FromObjects()", s.FromObjects(model))
		return s.HashValue()
	}

	personHash := hashOf(t, person{})
	if personHash == 0 {
		t.Fatal("HashValue() person = 0")
	}
	if got := hashOf(t, person{}); got != personHash {
		t.Errorf("HashValue() person unstable: %d vs %d", got, personHash)
	}
	if hotelHash := hashOf(t, hotelModel()); hotelHash == personHash {
		t.Errorf("HashValue() hotel collided with person: %d", hotelHash)
	}

	s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
	assertNoError(t, "FromObjects()", s.FromObjects(person{}))
	if s.Checksum() != s.HashValue() {
		t.Errorf("Checksum() = %d, HashValue() = %d", s.Checksum(), s.HashValue())
	}
}
