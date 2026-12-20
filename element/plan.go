package element

import (
	"fmt"
	"strings"

	"github.com/pingcap/tidb/pkg/parser/ast"
	"github.com/sunary/sqlize/utils"
)

// ChangeKind is a structured migration operation.
type ChangeKind string

const (
	ChangeCreateTable    ChangeKind = "create_table"
	ChangeDropTable      ChangeKind = "drop_table"
	ChangeAddColumn      ChangeKind = "add_column"
	ChangeDropColumn     ChangeKind = "drop_column"
	ChangeModifyColumn   ChangeKind = "modify_column"
	ChangeRenameColumn   ChangeKind = "rename_column"
	ChangeAddIndex       ChangeKind = "add_index"
	ChangeDropIndex      ChangeKind = "drop_index"
	ChangeModifyIndex    ChangeKind = "modify_index"
	ChangeRenameIndex    ChangeKind = "rename_index"
	ChangeAddPrimaryKey  ChangeKind = "add_primary_key"
	ChangeDropPrimaryKey ChangeKind = "drop_primary_key"
	ChangeAddForeignKey  ChangeKind = "add_foreign_key"
	ChangeDropForeignKey ChangeKind = "drop_foreign_key"
	ChangeComment        ChangeKind = "comment"
)

// Change is one structured schema operation.
type Change struct {
	Kind    ChangeKind
	Table   string
	Name    string
	OldName string
	Columns []string
	After   string
	Unique  bool
}

type plannedChange struct {
	Change
	sql string
}

// Plan is the structured migration that SQL is rendered from.
type Plan struct {
	Up   []Change
	Down []Change

	up   []plannedChange
	down []plannedChange
}

// Empty reports whether the plan has no changes.
func (p Plan) Empty() bool {
	return len(p.Up) == 0 && len(p.Down) == 0
}

// UpSQL renders the up migration from the plan.
func (p Plan) UpSQL() string {
	return renderPlanSQL(p.up)
}

// DownSQL renders the down migration from the plan.
func (p Plan) DownSQL() string {
	return renderPlanSQL(p.down)
}

func renderPlanSQL(changes []plannedChange) string {
	if len(changes) == 0 {
		return ""
	}

	tables := make([]string, 0)
	current := ""
	stmts := make([]string, 0)
	flush := func() {
		if len(stmts) == 0 {
			return
		}
		tables = append(tables, strings.Join(stmts, "\n"))
		stmts = stmts[:0]
	}

	for _, change := range changes {
		if change.sql == "" {
			continue
		}
		if current != "" && change.Table != current {
			flush()
		}
		current = change.Table
		stmts = append(stmts, change.sql)
	}
	flush()

	return strings.Join(tables, "\n\n")
}

// Plan builds the structured up/down changes for the current migration.
func (m Migration) Plan() Plan {
	up := make([]plannedChange, 0)
	down := make([]plannedChange, 0)

	for i := range m.Tables {
		if m.Tables[i].Name == utils.DefaultMigrationTable {
			continue
		}

		m.Tables[i].Arrange()
		up = append(up, m.Tables[i].planUp()...)
		down = append(down, m.Tables[i].planDown()...)
	}

	return Plan{
		Up:   publicChanges(up),
		Down: publicChanges(down),
		up:   up,
		down: down,
	}
}

func publicChanges(planned []plannedChange) []Change {
	changes := make([]Change, len(planned))
	for i := range planned {
		changes[i] = planned[i].Change
	}
	return changes
}

func (t Table) planUp() []plannedChange {
	changes := make([]plannedChange, 0)
	colChanges, dropCols := t.planColumnUp()
	changes = append(changes, colChanges...)
	changes = append(changes, t.planIndexUp(dropCols)...)
	changes = append(changes, t.planForeignKeyUp(dropCols)...)
	return changes
}

func (t Table) planDown() []plannedChange {
	changes := make([]plannedChange, 0)
	colChanges, dropCols := t.planColumnDown()
	changes = append(changes, colChanges...)
	changes = append(changes, t.planIndexDown(dropCols)...)
	changes = append(changes, t.planForeignKeyDown(dropCols)...)
	return changes
}

func (t Table) planColumnUp() ([]plannedChange, map[string]struct{}) {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		dropCols := make(map[string]struct{})
		for i := range t.Columns {
			if t.Columns[i].Action == MigrateNoAction {
				continue
			}

			after := ""
			if t.Columns[i].Action == MigrateAddAction {
				for j := i - 1; j >= 0; j-- {
					if t.Columns[j].Action != MigrateRemoveAction {
						after = t.Columns[j].Name
						break
					}
				}
			} else if t.Columns[i].Action == MigrateRemoveAction {
				dropCols[t.Columns[i].Name] = struct{}{}
			}

			sqls := t.Columns[i].migrationUp(t.Name, "", -1)
			if !ignoreFieldOrder && after != "" {
				sqls = t.Columns[i].migrationUp(t.Name, after, -1)
			}
			changes = append(changes, plannedFromSQL(columnChange(t.Name, t.Columns[i], after), sqls)...)
		}
		return changes, dropCols

	case MigrateAddAction:
		maxIdent := 0
		if len(t.Columns) > 0 {
			maxIdent = len(t.Columns[0].Name)
		}
		for i := range t.Columns {
			if t.Columns[i].Action == MigrateAddAction || t.Columns[i].Action == MigrateModifyAction || t.Columns[i].Action == MigrateRenameAction {
				if len(t.Columns[i].Name) > maxIdent {
					maxIdent = len(t.Columns[i].Name)
				}
			}
		}

		strCols := make([]string, 0)
		commentChanges := make([]plannedChange, 0)
		columns := make([]string, 0)
		for i := range t.Columns {
			switch t.Columns[i].Action {
			case MigrateAddAction:
				strCols = append(strCols, " "+t.Columns[i].migrationUp("", "", maxIdent)[0])
				columns = append(columns, t.Columns[i].Name)
			case MigrateModifyAction, MigrateRenameAction:
				nCol := t.Columns[i]
				nCol.Action = MigrateAddAction
				strCols = append(strCols, " "+nCol.migrationUp("", "", maxIdent)[0])
				columns = append(columns, t.Columns[i].Name)
			}
			commentChanges = append(commentChanges, plannedFromSQL(Change{
				Kind:  ChangeComment,
				Table: t.Name,
				Name:  t.Columns[i].Name,
			}, t.Columns[i].migrationCommentUp(t.Name))...)
		}

		createSQL := ""
		if sql != nil {
			createSQL = sprintfCreateTable(t.Name, strCols)
		}
		changes := []plannedChange{{
			Change: Change{Kind: ChangeCreateTable, Table: t.Name, Name: t.Name, Columns: columns},
			sql:    createSQL,
		}}
		return append(changes, commentChanges...), nil

	case MigrateRemoveAction:
		return []plannedChange{{
			Change: Change{Kind: ChangeDropTable, Table: t.Name, Name: t.Name},
			sql:    sprintfDropTable(t.Name),
		}}, nil

	default:
		return nil, nil
	}
}

func (t Table) planColumnDown() ([]plannedChange, map[string]struct{}) {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		dropCols := make(map[string]struct{})
		for i := range t.Columns {
			if t.Columns[i].Action == MigrateNoAction {
				continue
			}

			after := ""
			if t.Columns[i].Action == MigrateRemoveAction {
				for j := i - 1; j >= 0; j-- {
					if t.Columns[j].Action != MigrateAddAction {
						after = t.Columns[j].Name
						break
					}
				}
			} else if t.Columns[i].Action == MigrateAddAction {
				dropCols[t.Columns[i].Name] = struct{}{}
			}

			sqls := t.Columns[i].migrationDown(t.Name, "")
			if !ignoreFieldOrder && after != "" {
				sqls = t.Columns[i].migrationDown(t.Name, after)
			}
			changes = append(changes, plannedFromSQL(invertColumnChange(t.Name, t.Columns[i], after), sqls)...)
		}
		return changes, dropCols

	case MigrateAddAction:
		t.Action = MigrateRemoveAction
		return t.planColumnUp()

	case MigrateRemoveAction:
		t.Action = MigrateAddAction
		return t.planColumnUp()

	default:
		return nil, nil
	}
}

func (t Table) planIndexUp(dropCols map[string]struct{}) []plannedChange {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		for i := range t.Indexes {
			if t.Indexes[i].Action == MigrateNoAction {
				continue
			}
			if _, ok := dropCols[firstColumn(t.Indexes[i].Columns)]; t.Indexes[i].Action == MigrateRemoveAction && ok {
				continue
			}
			changes = append(changes, plannedFromSQL(indexChange(t.Name, t.Indexes[i]), t.Indexes[i].migrationUp(t.Name))...)
		}
		return changes

	case MigrateAddAction:
		changes := make([]plannedChange, 0)
		for i := range t.Indexes {
			if t.Indexes[i].Action == MigrateAddAction {
				changes = append(changes, plannedFromSQL(indexChange(t.Name, t.Indexes[i]), t.Indexes[i].migrationUp(t.Name))...)
			}
		}
		return changes

	default:
		return nil
	}
}

func (t Table) planIndexDown(dropCols map[string]struct{}) []plannedChange {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		for i := range t.Indexes {
			if t.Indexes[i].Action == MigrateNoAction {
				continue
			}
			if _, ok := dropCols[firstColumn(t.Indexes[i].Columns)]; t.Indexes[i].Action == MigrateRemoveAction && ok {
				continue
			}
			changes = append(changes, plannedFromSQL(invertIndexChange(t.Name, t.Indexes[i]), t.Indexes[i].migrationDown(t.Name))...)
		}
		return changes

	case MigrateAddAction:
		t.Action = MigrateRemoveAction
		return t.planIndexUp(dropCols)

	case MigrateRemoveAction:
		t.Action = MigrateAddAction
		return t.planIndexUp(dropCols)

	default:
		return nil
	}
}

func (t Table) planForeignKeyUp(dropCols map[string]struct{}) []plannedChange {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		for i := range t.ForeignKeys {
			if t.ForeignKeys[i].Action == MigrateNoAction {
				continue
			}
			if _, ok := dropCols[t.ForeignKeys[i].Column]; t.ForeignKeys[i].Action == MigrateRemoveAction && ok {
				continue
			}
			changes = append(changes, plannedFromSQL(foreignKeyChange(t.Name, t.ForeignKeys[i]), t.ForeignKeys[i].migrationUp(t.Name))...)
		}
		return changes

	case MigrateAddAction:
		changes := make([]plannedChange, 0)
		for i := range t.ForeignKeys {
			if t.ForeignKeys[i].Action == MigrateAddAction {
				changes = append(changes, plannedFromSQL(foreignKeyChange(t.Name, t.ForeignKeys[i]), t.ForeignKeys[i].migrationUp(t.Name))...)
			}
		}
		return changes

	default:
		return nil
	}
}

func (t Table) planForeignKeyDown(dropCols map[string]struct{}) []plannedChange {
	switch t.Action {
	case MigrateNoAction:
		changes := make([]plannedChange, 0)
		for i := range t.ForeignKeys {
			if t.ForeignKeys[i].Action == MigrateNoAction {
				continue
			}
			if _, ok := dropCols[t.ForeignKeys[i].Column]; t.ForeignKeys[i].Action == MigrateRemoveAction && ok {
				continue
			}
			changes = append(changes, plannedFromSQL(invertForeignKeyChange(t.Name, t.ForeignKeys[i]), t.ForeignKeys[i].migrationDown(t.Name))...)
		}
		return changes

	case MigrateAddAction:
		t.Action = MigrateRemoveAction
		return t.planForeignKeyUp(dropCols)

	case MigrateRemoveAction:
		t.Action = MigrateAddAction
		return t.planForeignKeyUp(dropCols)

	default:
		return nil
	}
}

func plannedFromSQL(change Change, sqls []string) []plannedChange {
	if len(sqls) == 0 {
		if change.Kind == ChangeComment {
			return nil
		}
		return []plannedChange{{Change: change}}
	}

	planned := make([]plannedChange, 0, len(sqls))
	for i, stmt := range sqls {
		item := change
		if i > 0 && change.Kind == ChangeModifyIndex {
			item.Kind = ChangeAddIndex
		}
		planned = append(planned, plannedChange{Change: item, sql: stmt})
	}
	return planned
}

func columnChange(table string, col Column, after string) Change {
	change := Change{Table: table, Name: col.Name, OldName: col.OldName, After: after}
	switch col.Action {
	case MigrateAddAction:
		change.Kind = ChangeAddColumn
	case MigrateRemoveAction:
		change.Kind = ChangeDropColumn
	case MigrateModifyAction, MigrateRevertAction:
		change.Kind = ChangeModifyColumn
	case MigrateRenameAction:
		change.Kind = ChangeRenameColumn
	}
	return change
}

func invertColumnChange(table string, col Column, after string) Change {
	inverted := col
	switch col.Action {
	case MigrateAddAction:
		inverted.Action = MigrateRemoveAction
	case MigrateRemoveAction:
		inverted.Action = MigrateAddAction
	case MigrateModifyAction:
		inverted.Action = MigrateRevertAction
	case MigrateRenameAction:
		inverted.Name, inverted.OldName = col.OldName, col.Name
	}
	return columnChange(table, inverted, after)
}

func indexChange(table string, idx Index) Change {
	change := Change{
		Table:   table,
		Name:    idx.Name,
		OldName: idx.OldName,
		Columns: append([]string{}, idx.Columns...),
		Unique:  idx.Typ == ast.IndexKeyTypeUnique,
	}
	if idx.CnsTyp == ast.ConstraintPrimaryKey {
		switch idx.Action {
		case MigrateRemoveAction:
			change.Kind = ChangeDropPrimaryKey
		default:
			change.Kind = ChangeAddPrimaryKey
		}
		return change
	}

	switch idx.Action {
	case MigrateAddAction:
		change.Kind = ChangeAddIndex
	case MigrateRemoveAction:
		change.Kind = ChangeDropIndex
	case MigrateModifyAction:
		change.Kind = ChangeModifyIndex
	case MigrateRenameAction:
		change.Kind = ChangeRenameIndex
	}
	return change
}

func invertIndexChange(table string, idx Index) Change {
	inverted := idx
	switch idx.Action {
	case MigrateAddAction:
		inverted.Action = MigrateRemoveAction
	case MigrateRemoveAction:
		inverted.Action = MigrateAddAction
	case MigrateRenameAction:
		inverted.Name, inverted.OldName = idx.OldName, idx.Name
	}
	return indexChange(table, inverted)
}

func foreignKeyChange(table string, fk ForeignKey) Change {
	change := Change{
		Table:   table,
		Name:    fk.Name,
		Columns: []string{fk.Column},
	}
	if fk.Action == MigrateRemoveAction {
		change.Kind = ChangeDropForeignKey
	} else {
		change.Kind = ChangeAddForeignKey
	}
	return change
}

func invertForeignKeyChange(table string, fk ForeignKey) Change {
	inverted := fk
	if fk.Action == MigrateAddAction {
		inverted.Action = MigrateRemoveAction
	} else if fk.Action == MigrateRemoveAction {
		inverted.Action = MigrateAddAction
	}
	return foreignKeyChange(table, inverted)
}

func firstColumn(cols []string) string {
	if len(cols) == 0 {
		return ""
	}
	return cols[0]
}

func sprintfCreateTable(name string, cols []string) string {
	return fmt.Sprintf(sql.CreateTableStm(), sql.EscapeSqlName(name), strings.Join(cols, ",\n"), "")
}

func sprintfDropTable(name string) string {
	return fmt.Sprintf(sql.DropTableStm(), sql.EscapeSqlName(name))
}
