package inspect

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/sunary/sqlize/sqltemplates"
)

// SchemaSQL returns CREATE statements for the current database schema.
func SchemaSQL(ctx context.Context, db *sql.DB, dialect sqltemplates.SqlDialect) ([]string, error) {
	switch dialect {
	case sqltemplates.PostgresDialect:
		return postgresSchemaSQL(ctx, db)
	case sqltemplates.SqliteDialect:
		return sqliteSchemaSQL(ctx, db)
	case sqltemplates.SqlserverDialect:
		return sqlserverSchemaSQL(ctx, db)
	default:
		return mysqlSchemaSQL(ctx, db)
	}
}

// Version reads the current migration version from the tracking table.
func Version(ctx context.Context, db *sql.DB, dialect sqltemplates.SqlDialect, table string) (version int64, dirty bool, err error) {
	query := fmt.Sprintf("SELECT version, dirty FROM %s LIMIT 1", quoteIdent(dialect, table))
	if dialect == sqltemplates.SqlserverDialect {
		query = fmt.Sprintf("SELECT TOP 1 version, dirty FROM %s", quoteIdent(dialect, table))
	}

	var dirtyVal any
	err = db.QueryRowContext(ctx, query).Scan(&version, &dirtyVal)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		if missingTable(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return version, asBool(dirtyVal), nil
}

func quoteIdent(dialect sqltemplates.SqlDialect, name string) string {
	switch dialect {
	case sqltemplates.PostgresDialect, sqltemplates.SqliteDialect:
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	case sqltemplates.SqlserverDialect:
		return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
	default:
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
}

func missingTable(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") ||
		strings.Contains(msg, "doesn't exist") ||
		strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "invalid object name")
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case int64:
		return t != 0
	case int32:
		return t != 0
	case []byte:
		s := strings.ToLower(string(t))
		return s == "1" || s == "true" || s == "t"
	case string:
		s := strings.ToLower(t)
		return s == "1" || s == "true" || s == "t"
	default:
		return false
	}
}

func queryStrings(ctx context.Context, db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		if value.Valid && strings.TrimSpace(value.String) != "" {
			out = append(out, value.String)
		}
	}
	return out, rows.Err()
}
