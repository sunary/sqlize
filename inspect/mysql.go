package inspect

import (
	"context"
	"database/sql"
	"fmt"
)

func mysqlSchemaSQL(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SHOW FULL TABLES WHERE Table_type = 'BASE TABLE'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tables := make([]string, 0)
	for rows.Next() {
		var table, tableType string
		if err := rows.Scan(&table, &tableType); err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stmts := make([]string, 0, len(tables))
	for _, table := range tables {
		var name, createSQL string
		query := fmt.Sprintf("SHOW CREATE TABLE `%s`", table)
		if err := db.QueryRowContext(ctx, query).Scan(&name, &createSQL); err != nil {
			return nil, err
		}
		if createSQL != "" {
			stmts = append(stmts, createSQL+";")
		}
	}
	return stmts, nil
}
