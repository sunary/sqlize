package inspect

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/sunary/sqlize/sqltemplates"
)

func sqlserverSchemaSQL(ctx context.Context, db *sql.DB) ([]string, error) {
	tables, err := queryStrings(ctx, db, `
SELECT TABLE_NAME
FROM INFORMATION_SCHEMA.TABLES
WHERE TABLE_TYPE = 'BASE TABLE'
ORDER BY TABLE_NAME`)
	if err != nil {
		return nil, err
	}

	stmts := make([]string, 0)
	for _, table := range tables {
		createSQL, err := sqlserverCreateTable(ctx, db, table)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, createSQL)
	}

	indexes, err := sqlserverIndexes(ctx, db)
	if err != nil {
		return nil, err
	}
	return append(stmts, indexes...), nil
}

func sqlserverCreateTable(ctx context.Context, db *sql.DB, table string) (string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT COLUMN_NAME, DATA_TYPE, CHARACTER_MAXIMUM_LENGTH, IS_NULLABLE, COLUMN_DEFAULT
FROM INFORMATION_SCHEMA.COLUMNS
WHERE TABLE_NAME = @p1
ORDER BY ORDINAL_POSITION`, table)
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
		col := fmt.Sprintf(" %s %s", quoteIdent(sqltemplates.SqlserverDialect, name), typ)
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
SELECT kcu.COLUMN_NAME
FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
  ON tc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME
WHERE tc.TABLE_NAME = @p1
  AND tc.CONSTRAINT_TYPE = 'PRIMARY KEY'
ORDER BY kcu.ORDINAL_POSITION`, table)
	if err != nil {
		return "", err
	}
	if len(pk) > 0 {
		quoted := make([]string, len(pk))
		for i, col := range pk {
			quoted[i] = quoteIdent(sqltemplates.SqlserverDialect, col)
		}
		cols = append(cols, " PRIMARY KEY ("+strings.Join(quoted, ", ")+")")
	}

	return fmt.Sprintf("CREATE TABLE %s (\n%s\n);", quoteIdent(sqltemplates.SqlserverDialect, table), strings.Join(cols, ",\n")), nil
}

func sqlserverIndexes(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT i.name, t.name, i.is_unique, c.name
FROM sys.indexes i
JOIN sys.tables t ON i.object_id = t.object_id
JOIN sys.index_columns ic ON i.object_id = ic.object_id AND i.index_id = ic.index_id
JOIN sys.columns c ON ic.object_id = c.object_id AND ic.column_id = c.column_id
WHERE i.is_primary_key = 0 AND i.name IS NOT NULL
ORDER BY i.name, ic.key_ordinal`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type indexDef struct {
		table   string
		unique  bool
		columns []string
	}
	order := make([]string, 0)
	indexes := map[string]*indexDef{}
	for rows.Next() {
		var name, table, column string
		var unique bool
		if err := rows.Scan(&name, &table, &unique, &column); err != nil {
			return nil, err
		}
		idx, ok := indexes[name]
		if !ok {
			idx = &indexDef{table: table, unique: unique}
			indexes[name] = idx
			order = append(order, name)
		}
		idx.columns = append(idx.columns, quoteIdent(sqltemplates.SqlserverDialect, column))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stmts := make([]string, 0, len(order))
	for _, name := range order {
		idx := indexes[name]
		kind := "INDEX"
		if idx.unique {
			kind = "UNIQUE INDEX"
		}
		stmts = append(stmts, fmt.Sprintf("CREATE %s %s ON %s(%s);",
			kind,
			quoteIdent(sqltemplates.SqlserverDialect, name),
			quoteIdent(sqltemplates.SqlserverDialect, idx.table),
			strings.Join(idx.columns, ", ")))
	}
	return stmts, nil
}
