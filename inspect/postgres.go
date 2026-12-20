package inspect

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/sunary/sqlize/sqltemplates"
)

func postgresSchemaSQL(ctx context.Context, db *sql.DB) ([]string, error) {
	tables, err := queryStrings(ctx, db, `
SELECT table_name
FROM information_schema.tables
WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
ORDER BY table_name`)
	if err != nil {
		return nil, err
	}

	stmts := make([]string, 0)
	for _, table := range tables {
		createSQL, err := postgresCreateTable(ctx, db, table)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, createSQL)
	}

	indexes, err := queryStrings(ctx, db, `
SELECT indexdef
FROM pg_indexes
WHERE schemaname = 'public'
  AND indexname NOT IN (
    SELECT constraint_name
    FROM information_schema.table_constraints
    WHERE table_schema = 'public' AND constraint_type = 'PRIMARY KEY'
  )
ORDER BY indexname`)
	if err != nil {
		return nil, err
	}
	for _, indexSQL := range indexes {
		if !strings.HasSuffix(indexSQL, ";") {
			indexSQL += ";"
		}
		stmts = append(stmts, indexSQL)
	}
	return stmts, nil
}

func postgresCreateTable(ctx context.Context, db *sql.DB, table string) (string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT column_name, data_type, character_maximum_length, is_nullable, column_default
FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = $1
ORDER BY ordinal_position`, table)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	cols := make([]string, 0)
	for rows.Next() {
		var name, dataType, nullable string
		var maxLen sql.NullInt64
		var def sql.NullString
		if err := rows.Scan(&name, &dataType, &maxLen, &nullable, &def); err != nil {
			return "", err
		}

		typ := strings.ToUpper(dataType)
		if maxLen.Valid && maxLen.Int64 > 0 {
			typ = fmt.Sprintf("%s(%d)", typ, maxLen.Int64)
		}
		col := fmt.Sprintf(" %s %s", quoteIdent(sqltemplates.PostgresDialect, name), typ)
		if strings.EqualFold(nullable, "NO") {
			col += " NOT NULL"
		}
		if def.Valid && def.String != "" {
			col += " DEFAULT " + def.String
		}
		cols = append(cols, col)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	pk, err := queryStrings(ctx, db, `
SELECT kcu.column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_name = kcu.constraint_name
 AND tc.table_schema = kcu.table_schema
WHERE tc.table_schema = 'public'
  AND tc.table_name = $1
  AND tc.constraint_type = 'PRIMARY KEY'
ORDER BY kcu.ordinal_position`, table)
	if err != nil {
		return "", err
	}
	if len(pk) > 0 {
		quoted := make([]string, len(pk))
		for i, col := range pk {
			quoted[i] = quoteIdent(sqltemplates.PostgresDialect, col)
		}
		cols = append(cols, " PRIMARY KEY ("+strings.Join(quoted, ", ")+")")
	}

	return fmt.Sprintf("CREATE TABLE %s (\n%s\n);", quoteIdent(sqltemplates.PostgresDialect, table), strings.Join(cols, ",\n")), nil
}
