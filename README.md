# SQLize

![github action](https://github.com/sunary/sqlize/actions/workflows/go.yml/badge.svg)

English | [中文](README_zh.md)

SQLize generates and manages database migrations by comparing schema sources: Go structs, SQL files, migration folders, and live databases.

```
desired schema  ──┐
                  ├──► Diff ──► Plan ──► up/down SQL
current schema  ──┘
```

## Install

```bash
go get github.com/sunary/sqlize
go install github.com/sunary/sqlize/cmd@latest
```

## CLI

```bash
sqlize diff --from migrations --to models
sqlize plan
sqlize generate add_users_email
sqlize status --db $DSN
```

| Command | Purpose |
| --- | --- |
| `diff` | Print migration SQL between two sources |
| `plan` | Print structured changes |
| `generate` | Write the next sequential up/down files |
| `status` | Report version, checksum, pending changes, and drift |

`models` is a SQL file or a folder of `.sql` files. `migrations` is the migration folder. `status --db` compares the live database with that folder.

Useful flags: `--dialect mysql|postgres|sqlite|sqlserver`, `--migrations`, `--models`, `--db`.

## Library

```golang
package main

import (
	"log"

	"github.com/sunary/sqlize"
)

func main() {
	folder := "migrations/"
	latest := sqlize.NewSqlize(sqlize.WithMigrationFolder(folder))
	if err := latest.FromObjects(YourModels()...); err != nil {
		log.Fatal(err)
	}

	current := sqlize.NewSqlize(sqlize.WithMigrationFolder(folder))
	if err := current.FromMigrationFolder(); err != nil {
		log.Fatal(err)
	}
	if err := current.DetectDrift(); err != nil {
		log.Fatal(err)
	}
	if err := latest.Diff(*current); err != nil {
		log.Fatal(err)
	}

	if err := latest.WriteMigration("add_users_email"); err != nil {
		log.Fatal(err)
	}
}
```

### Sources

| Method | Source |
| --- | --- |
| `FromObjects` | Go structs |
| `FromString` | SQL text |
| `FromSQLPath` | SQL file or folder |
| `FromMigrationFolder` | Migration history |
| `FromDatabase` | Live database |

### Versions

Each generated migration has a sequential **version** for order and a **checksum** for drift detection.

- `NextVersion()` returns the next sequential number
- `Checksum()` returns the schema hash captured at load time
- `WriteMigration(name)` writes `000001_name.up.sql` / `.down.sql`
- `DetectDrift()` returns `ErrSchemaDrift` when the recorded checksum does not match replayed history

Files are compatible with `golang-migrate/migrate`. Version SQL is stored in `schema_migrations(version, dirty)`.

## Options

- Dialect: MySQL by default; `WithPostgresql()`, `WithSqlite()`, `WithSqlserver()`
- `WithSqlLowercase()` for lowercase SQL
- `WithPluralTableName()` for plural table names
- `WithCommentGenerate()` to emit column comments
- `WithSqlTag("gorm")` to read a different struct tag

## Struct tags

Tags accept `snake_case` and `camelCase`.

| Tag | Meaning |
| --- | --- |
| `sql:"-"` | Ignore field |
| `sql:"column:name"` | Column name |
| `sql:"type:VARCHAR(64)"` | Column type |
| `sql:"primary_key"` | Primary key |
| `sql:"auto_increment"` | Auto increment |
| `sql:"default:CURRENT_TIMESTAMP"` | Default value |
| `sql:"index"` / `sql:"unique"` | Index |
| `sql:"index:idx_name"` | Named index |
| `sql:"index_columns:a,b"` | Composite index |
| `sql:"foreign_key:user_id;references:user_id"` | Foreign key |
| `sql:"embedded"` / `sql:"squash"` | Embed struct |
| `sql:"embedded_prefix:base_"` | Embed with prefix |

MySQL integer types are widened: `TINYINT` → `tinyint(4)`, `INT` → `int(11)`, `BIGINT` → `bigint(20)`.

Pointer fields need a concrete type, for example `*time.Time` with `sql:"type:DATETIME"`, or `sql.NullTime`.

## Export

```golang
sqlize.MermaidJsErd()  // ERD
sqlize.AvroSchema()    // MySQL only
```
