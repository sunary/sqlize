package mermaidjs

import (
	"encoding/base64"
	"strings"

	"github.com/sunary/sqlize/element"
)

const (
	erdHeader           = "erDiagram"
	liveURL             = "https://mermaid.ink/img/"
	defaultRelationType = "}o--||" // many-to-one
)

// MermaidJs builds a Mermaid ER diagram from schema tables.
type MermaidJs struct {
	entities  []string
	relations []string
	seenRel   map[string]struct{}
}

// NewMermaidJs builds a diagram from the given tables.
func NewMermaidJs(tables []element.Table) *MermaidJs {
	mm := &MermaidJs{seenRel: map[string]struct{}{}}
	for i := range tables {
		mm.AddTable(tables[i])
	}
	return mm
}

// AddTable adds one table and its foreign-key relations.
func (m *MermaidJs) AddTable(table element.Table) {
	if table.Action == element.MigrateRemoveAction {
		return
	}
	if m.seenRel == nil {
		m.seenRel = map[string]struct{}{}
	}

	var ent strings.Builder
	ent.WriteByte(' ')
	ent.WriteString(entityName(table.Name))
	ent.WriteString(" {\n")
	for _, col := range table.Columns {
		if col.Action == element.MigrateRemoveAction {
			continue
		}
		ent.WriteString(columnLine(col))
		ent.WriteByte('\n')
	}
	ent.WriteString(" }")
	m.entities = append(m.entities, ent.String())

	for _, rel := range table.ForeignKeys {
		if rel.Action == element.MigrateRemoveAction {
			continue
		}
		key := entityName(rel.Table) + "->" + entityName(rel.RefTable) + ":" + rel.Column
		if _, ok := m.seenRel[key]; ok {
			continue
		}
		m.seenRel[key] = struct{}{}
		m.relations = append(m.relations, relationLine(rel))
	}
}

// String returns the Mermaid erDiagram source.
func (m MermaidJs) String() string {
	parts := make([]string, 0, 1+len(m.entities)+len(m.relations))
	parts = append(parts, erdHeader)
	parts = append(parts, m.entities...)
	parts = append(parts, m.relations...)
	return strings.Join(parts, "\n")
}

// Live returns a mermaid.ink image URL for the diagram.
func (m MermaidJs) Live() string {
	return liveURL + base64.URLEncoding.EncodeToString([]byte(m.String()))
}

func columnLine(col element.Column) string {
	parts := []string{"  " + columnType(col.DataType()), col.Name}
	if constraint := col.Constraint(); constraint != "" {
		parts = append(parts, constraint)
	}
	if comment := strings.TrimSpace(col.CurrentAttr.Comment); comment != "" {
		parts = append(parts, `"`+comment+`"`)
	}
	return strings.Join(parts, " ")
}

func columnType(dataType string) string {
	if strings.HasPrefix(strings.ToLower(dataType), "enum") {
		return "enum"
	}
	return dataType
}

func relationLine(rel element.ForeignKey) string {
	return " " + entityName(rel.Table) + " " + defaultRelationType + " " + entityName(rel.RefTable) + ": " + rel.Column
}

func entityName(name string) string {
	return strings.ToUpper(strings.Trim(name, "`\"[]"))
}
