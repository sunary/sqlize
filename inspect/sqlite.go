package inspect

import (
	"context"
	"database/sql"
)

func sqliteSchemaSQL(ctx context.Context, db *sql.DB) ([]string, error) {
	return queryStrings(ctx, db, `
SELECT sql
FROM sqlite_master
WHERE type IN ('table', 'index')
  AND sql IS NOT NULL
  AND name NOT LIKE 'sqlite_%'
ORDER BY CASE type WHEN 'table' THEN 0 ELSE 1 END, name`)
}
