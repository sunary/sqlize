# SQLize

![github action](https://github.com/sunary/sqlize/actions/workflows/go.yml/badge.svg)

[English](README.md) | 中文

SQLize 通过比较 schema 来源生成并管理数据库迁移。来源可以是 Go 结构体、SQL 文件、迁移目录和线上数据库。

```
期望 schema  ──┐
               ├──► Diff ──► Plan ──► up/down SQL
当前 schema  ──┘
```

## 安装

```bash
go get github.com/sunary/sqlize
go install github.com/sunary/sqlize/cmd@latest
```

## 命令行

```bash
sqlize diff --from migrations --to models
sqlize plan
sqlize generate add_users_email
sqlize status --db $DSN
```

| 命令 | 作用 |
| --- | --- |
| `diff` | 打印两个来源之间的迁移 SQL |
| `plan` | 打印结构化变更 |
| `generate` | 写入下一组顺序 up/down 文件 |
| `status` | 报告版本、校验和、待执行变更和漂移 |

`models` 是一个 SQL 文件或包含 `.sql` 的目录。`migrations` 是迁移目录。`status --db` 会把线上数据库与该目录对比。

常用参数：`--dialect mysql|postgres|sqlite|sqlserver`、`--migrations`、`--models`、`--db`。

## 库用法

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

### 来源

| 方法 | 来源 |
| --- | --- |
| `FromObjects` | Go 结构体 |
| `FromString` | SQL 文本 |
| `FromSQLPath` | SQL 文件或目录 |
| `FromMigrationFolder` | 迁移历史 |
| `FromDatabase` | 线上数据库 |

### 版本

每个生成的迁移都有用于排序的顺序 **version**，以及用于漂移检测的 **checksum**。

- `NextVersion()` 返回下一个顺序版本号
- `Checksum()` 返回加载 schema 时记录的哈希
- `WriteMigration(name)` 写入 `000001_name.up.sql` / `.down.sql`
- `DetectDrift()` 在记录的校验和与重放结果不一致时返回 `ErrSchemaDrift`

文件兼容 `golang-migrate/migrate`。版本信息保存在 `schema_migrations(version, dirty)`。

## 选项

- 方言：默认 MySQL；可用 `WithPostgresql()`、`WithSqlite()`、`WithSqlserver()`
- `WithSqlLowercase()` 输出小写 SQL
- `WithPluralTableName()` 使用复数表名
- `WithCommentGenerate()` 生成列注释
- `WithSqlTag("gorm")` 读取其他结构体标签

## 结构体标签

标签支持 `snake_case` 和 `camelCase`。

| 标签 | 含义 |
| --- | --- |
| `sql:"-"` | 忽略字段 |
| `sql:"column:name"` | 列名 |
| `sql:"type:VARCHAR(64)"` | 列类型 |
| `sql:"primary_key"` | 主键 |
| `sql:"auto_increment"` | 自增 |
| `sql:"default:CURRENT_TIMESTAMP"` | 默认值 |
| `sql:"index"` / `sql:"unique"` | 索引 |
| `sql:"index:idx_name"` | 命名索引 |
| `sql:"index_columns:a,b"` | 复合索引 |
| `sql:"foreign_key:user_id;references:user_id"` | 外键 |
| `sql:"embedded"` / `sql:"squash"` | 嵌入结构体 |
| `sql:"embedded_prefix:base_"` | 带前缀嵌入 |

MySQL 整数类型会被加宽：`TINYINT` → `tinyint(4)`，`INT` → `int(11)`，`BIGINT` → `bigint(20)`。

指针字段需要明确类型，例如带 `sql:"type:DATETIME"` 的 `*time.Time`，或使用 `sql.NullTime`。

## 导出

```golang
sqlize.MermaidJsErd()  // ERD
sqlize.AvroSchema()    // 仅 MySQL
```
