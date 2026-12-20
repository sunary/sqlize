package utils

import (
	"strings"
)

const (
	gooseUpAnnotation             = "-- +goose Up"
	gooseDownAnnotation           = "-- +goose Down"
	gooseStatementBeginAnnotation = "-- +goose StatementBegin"
	gooseStatementEndAnnotation   = "-- +goose StatementEnd"
)

// GooseFile renders a goose SQL migration with Up and Down sections.
func GooseFile(up, down string) string {
	var b strings.Builder
	b.WriteString(gooseUpAnnotation)
	b.WriteByte('\n')
	b.WriteString(gooseStatementBeginAnnotation)
	b.WriteByte('\n')
	b.WriteString(strings.TrimSpace(up))
	b.WriteByte('\n')
	b.WriteString(gooseStatementEndAnnotation)
	b.WriteString("\n\n")
	b.WriteString(gooseDownAnnotation)
	b.WriteByte('\n')
	b.WriteString(gooseStatementBeginAnnotation)
	b.WriteByte('\n')
	b.WriteString(strings.TrimSpace(down))
	b.WriteByte('\n')
	b.WriteString(gooseStatementEndAnnotation)
	b.WriteByte('\n')
	return b.String()
}

// GooseUpSQL returns the Up section of a goose migration file.
// Files without goose annotations are returned unchanged.
func GooseUpSQL(sql string) string {
	upIdx := indexGooseAnnotation(sql, gooseUpAnnotation)
	if upIdx < 0 {
		return sql
	}

	body := sql[upIdx+len(gooseUpAnnotation):]
	if downIdx := indexGooseAnnotation(body, gooseDownAnnotation); downIdx >= 0 {
		body = body[:downIdx]
	}
	return stripGooseStatements(body)
}

func indexGooseAnnotation(sql, annotation string) int {
	lines := strings.Split(sql, "\n")
	offset := 0
	for _, line := range lines {
		if strings.EqualFold(strings.TrimSpace(line), annotation) && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			return offset
		}
		offset += len(line) + 1
	}
	return -1
}

func stripGooseStatements(sql string) string {
	lines := strings.Split(sql, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.EqualFold(trim, gooseStatementBeginAnnotation) || strings.EqualFold(trim, gooseStatementEndAnnotation) {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
