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

	personSQL := hashSQL(t, "CREATE TABLE person (id int(11) PRIMARY KEY);")
	usersSQL := hashSQL(t, "CREATE TABLE users (id int(11) PRIMARY KEY);")
	if personSQL == usersSQL {
		t.Errorf("HashValue() ignored table name: %d", personSQL)
	}
	if quoted := hashSQL(t, "CREATE TABLE `person` (id int(11) PRIMARY KEY);"); quoted != personSQL {
		t.Errorf("HashValue() quoted table = %d, unquoted = %d", quoted, personSQL)
	}

	s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
	assertNoError(t, "FromObjects()", s.FromObjects(person{}))
	if s.Checksum() != s.HashValue() {
		t.Errorf("Checksum() = %d, HashValue() = %d", s.Checksum(), s.HashValue())
	}
}

func hashSQL(t *testing.T, sql string) int64 {
	t.Helper()
	s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
	assertNoError(t, "FromString()", s.FromString(sql))
	return s.HashValue()
}
