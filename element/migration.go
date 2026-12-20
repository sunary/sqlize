package element

import (
	"crypto/md5"
	"encoding/binary"
	"sort"
	"strings"

	"github.com/pingcap/tidb/pkg/parser/ast"
	"github.com/sunary/sqlize/sqltemplates"
)

var (
	sql              *sqltemplates.Sql
	ignoreFieldOrder bool
)

// Migration ...
type Migration struct {
	currentTable string
	Tables       []Table
	tableIndexes map[string]int
}

// NewMigration ...
func NewMigration(dialect sqltemplates.SqlDialect, lowercase, ignoreOrder bool) Migration {
	sql = sqltemplates.NewSql(dialect, lowercase)
	ignoreFieldOrder = ignoreOrder

	return Migration{
		Tables:       []Table{},
		tableIndexes: map[string]int{},
	}
}

// Using set current table
func (m *Migration) Using(tbName string) {
	if tbName != "" {
		m.currentTable = tbName
	}
}

// AddTable ...
func (m *Migration) AddTable(tb Table) {
	id := m.getIndexTable(tb.Name)
	if id == -1 {
		m.Tables = append(m.Tables, tb)
		m.tableIndexes[tb.Name] = len(m.Tables) - 1
		return
	}

	m.Tables[id] = tb
}

// ForgetTable removes a loaded table without generating a drop.
func (m *Migration) ForgetTable(tbName string) {
	id := m.getIndexTable(tbName)
	if id == -1 {
		want := normalizeIdent(tbName)
		for i := range m.Tables {
			if normalizeIdent(m.Tables[i].Name) == want {
				id = i
				break
			}
		}
	}
	if id == -1 {
		return
	}

	name := m.Tables[id].Name
	m.Tables = append(m.Tables[:id], m.Tables[id+1:]...)
	delete(m.tableIndexes, name)
	delete(m.tableIndexes, tbName)
	for i := id; i < len(m.Tables); i++ {
		m.tableIndexes[m.Tables[i].Name] = i
	}
}

func normalizeIdent(name string) string {
	return strings.Trim(name, "`\"[]")
}

// RemoveTable ...
func (m *Migration) RemoveTable(tbName string) {
	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateRemoveAction)
		m.Tables = append(m.Tables, *tb)
		m.tableIndexes[tb.Name] = len(m.Tables) - 1
		return
	}

	if m.Tables[id].Action == MigrateAddAction {
		m.Tables[id].Action = MigrateNoAction
	} else {
		m.Tables[id].Action = MigrateRemoveAction
	}
}

// RenameTable ...
func (m *Migration) RenameTable(oldName, newName string) {
	if id := m.getIndexTable(oldName); id >= 0 {
		m.Tables[id].Action = MigrateRemoveAction
		m.Tables[id].OldName = oldName
		m.Tables[id].Name = newName
		m.tableIndexes[newName] = id
		delete(m.tableIndexes, oldName)
	}
}

// AddColumn ...
func (m *Migration) AddColumn(tbName string, col Column) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].AddColumn(col)
}

// SetColumnPosition ...
func (m *Migration) SetColumnPosition(tbName string, pos *ast.ColumnPosition) {
	if tbName == "" {
		tbName = m.currentTable
	}

	if id := m.getIndexTable(tbName); id >= 0 {
		m.Tables[id].columnPosition = pos
	}
}

// RemoveColumn ...
func (m *Migration) RemoveColumn(tbName, colName string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].removeColumn(colName)
}

// RenameColumn ...
func (m *Migration) RenameColumn(tbName, oldName, newName string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	if id := m.getIndexTable(tbName); id >= 0 {
		m.Tables[id].RenameColumn(oldName, newName)
	}
}

// AddIndex ...
func (m *Migration) AddComment(tbName, colName, comment string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		return
	}

	colIdx := m.Tables[id].getIndexColumn(colName)
	if colIdx == -1 {
		return
	}

	m.Tables[id].Columns[colIdx].CurrentAttr.Comment = comment
}

// AddIndex ...
func (m *Migration) AddIndex(tbName string, idx Index) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].AddIndex(idx)
}

// RemoveIndex ...
func (m *Migration) RemoveIndex(tbName, idxName string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].RemoveIndex(idxName)
}

// RenameIndex ...
func (m *Migration) RenameIndex(tbName, oldName, newName string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	if id := m.getIndexTable(tbName); id >= 0 {
		m.Tables[id].RenameIndex(oldName, newName)
	}
}

// AddForeignKey ...
func (m *Migration) AddForeignKey(tbName string, fk ForeignKey) {
	if tbName == "" {
		tbName = m.currentTable
	}
	if fk.Table == "" {
		fk.Table = tbName
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].AddForeignKey(fk)
}

// RemoveForeignKey ...
func (m *Migration) RemoveForeignKey(tbName, fkName string) {
	if tbName == "" {
		tbName = m.currentTable
	}

	id := m.getIndexTable(tbName)
	if id == -1 {
		tb := NewTableWithAction(tbName, MigrateModifyAction)
		m.AddTable(*tb)
		id = len(m.Tables) - 1
	}

	m.Tables[id].RemoveForeignKey(fkName)
}

func (m Migration) getIndexTable(tableName string) int {
	if v, ok := m.tableIndexes[tableName]; ok {
		return v
	}

	return -1
}

// Diff differ between 2 migrations
func (m *Migration) Diff(old Migration) {
	for i := range m.Tables {
		if j := old.getIndexTable(m.Tables[i].Name); j >= 0 {
			m.Tables[i].Diff(old.Tables[j])
			m.Tables[i].Action = MigrateNoAction
		}
	}

	for j := range old.Tables {
		if i := m.getIndexTable(old.Tables[j].Name); i == -1 {
			old.Tables[j].Action = MigrateRemoveAction
			m.AddTable(old.Tables[j])
		}
	}
}

// HashValue ...
func (m Migration) HashValue() int64 {
	if len(m.Tables) == 0 {
		return 0
	}

	tbs := make([]string, len(m.Tables))
	for i := range m.Tables {
		tbs[i] = m.Tables[i].hashValue()
	}
	sort.Strings(tbs)

	strHash := strings.Join(tbs, ";")
	hash := md5.Sum([]byte(strHash))
	return int64(binary.BigEndian.Uint64(hash[:]))
}

// MigrationUp ...
func (m Migration) MigrationUp() string {
	return m.Plan().UpSQL()
}

// MigrationDown ...
func (m Migration) MigrationDown() string {
	return m.Plan().DownSQL()
}
