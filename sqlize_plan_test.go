package sqlize_test

import (
	"testing"

	"github.com/sunary/sqlize/element"
)

func TestPlan(t *testing.T) {
	t.Run(caseName(dialectMySQL, "create table"), func(t *testing.T) {
		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
		assertNoError(t, "FromObjects()", s.FromObjects(person{}))

		plan := s.Plan()
		assertChangeKinds(t, plan.Up, []element.ChangeKind{
			element.ChangeCreateTable,
			element.ChangeAddIndex,
		})
		assertChangeKinds(t, plan.Down, []element.ChangeKind{
			element.ChangeDropTable,
		})
		if plan.Up[0].Table != "person" || len(plan.Up[0].Columns) == 0 {
			t.Fatalf("create_table change = %+v", plan.Up[0])
		}
		if plan.Up[1].Name != "idx_name_age" || !plan.Up[1].Unique {
			t.Fatalf("add_index change = %+v", plan.Up[1])
		}
		assertSQL(t, "Plan.UpSQL()", plan.UpSQL(), fixture(t, "mysql/person.up.sql"))
		assertSQL(t, "StringUp()", s.StringUp(), plan.UpSQL())
	})

	t.Run(caseName(dialectMySQL, "add index"), func(t *testing.T) {
		plan := diffPlan(t, person{}, "mysql/person.schema.sql")
		assertChangeKinds(t, plan.Up, []element.ChangeKind{element.ChangeAddIndex})
		assertChangeKinds(t, plan.Down, []element.ChangeKind{element.ChangeDropIndex})
		assertSQL(t, "Plan.UpSQL()", plan.UpSQL(), fixture(t, "mysql/person.diff.up.sql"))
		assertSQL(t, "Plan.DownSQL()", plan.DownSQL(), fixture(t, "mysql/person.diff.down.sql"))
	})

	t.Run(caseName(dialectMySQL, "drop column"), func(t *testing.T) {
		plan := diffPlan(t, hotelModel(), "mysql/hotel.schema.sql")
		assertChangeKinds(t, plan.Up, []element.ChangeKind{element.ChangeDropColumn})
		assertChangeKinds(t, plan.Down, []element.ChangeKind{element.ChangeAddColumn})
		if plan.Up[0].Name != "star" {
			t.Fatalf("drop_column change = %+v", plan.Up[0])
		}
	})

	t.Run(caseName(dialectMySQL, "drop and add column"), func(t *testing.T) {
		plan := diffPlan(t, city{}, "mysql/city.schema.sql")
		assertChangeKinds(t, plan.Up, []element.ChangeKind{
			element.ChangeDropColumn,
			element.ChangeAddColumn,
		})
		if plan.Up[1].Name != "name" || plan.Up[1].After != "id" {
			t.Fatalf("add_column change = %+v", plan.Up[1])
		}
	})

	t.Run(caseName(dialectMySQL, "rename column"), func(t *testing.T) {
		plan := diffPlan(t, movie{}, "mysql/movie.schema.sql")
		assertChangeKinds(t, plan.Up, []element.ChangeKind{element.ChangeRenameColumn})
		if plan.Up[0].OldName != "released_at" || plan.Up[0].Name != "year_released" {
			t.Fatalf("rename_column change = %+v", plan.Up[0])
		}
	})

	t.Run(caseName(dialectMySQL, "create table with key"), func(t *testing.T) {
		s := newSqlize(t, sqlizeCase{dialect: dialectMySQL, comment: true})
		assertNoError(t, "FromObjects()", s.FromObjects(order{}))

		plan := s.Plan()
		assertChangeKinds(t, plan.Up, []element.ChangeKind{
			element.ChangeCreateTable,
			element.ChangeAddPrimaryKey,
			element.ChangeAddIndex,
			element.ChangeAddForeignKey,
		})
		assertSQL(t, "Plan.UpSQL()", plan.UpSQL(), fixture(t, "mysql/orders.up.sql"))
	})
}

func diffPlan(t *testing.T, model any, old string) element.Plan {
	t.Helper()

	latest := newSqlize(t, sqlizeCase{dialect: dialectMySQL, lowercase: true})
	assertNoError(t, "FromObjects()", latest.FromObjects(model))

	current := newSqlize(t, sqlizeCase{dialect: dialectMySQL})
	assertNoError(t, "FromString()", current.FromString(fixture(t, old)))
	assertNoError(t, "Diff()", latest.Diff(*current))
	return latest.Plan()
}

func assertChangeKinds(t *testing.T, changes []element.Change, want []element.ChangeKind) {
	t.Helper()
	if len(changes) != len(want) {
		t.Fatalf("got %d changes %+v, expected %d", len(changes), changes, len(want))
	}
	for i := range want {
		if changes[i].Kind != want[i] {
			t.Fatalf("change[%d] = %s, expected %s (%+v)", i, changes[i].Kind, want[i], changes[i])
		}
	}
}
