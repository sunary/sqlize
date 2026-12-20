package sqlparser

import (
	"regexp"
	"strings"
)

var (
	sqlserverGoBatch     = regexp.MustCompile(`(?im)^\s*GO\s*$`)
	sqlserverIdentity    = regexp.MustCompile(`(?i)\bIDENTITY\s*\(\s*\d+\s*,\s*\d+\s*\)`)
	sqlserverNVarcharMax = regexp.MustCompile(`(?i)\bN?VARCHAR\s*\(\s*MAX\s*\)`)
	sqlserverNVarchar    = regexp.MustCompile(`(?i)\bNVARCHAR\s*\(`)
	sqlserverNChar       = regexp.MustCompile(`(?i)\bNCHAR\s*\(`)
	sqlserverDatetime2   = regexp.MustCompile(`(?i)\bDATETIME2\b`)
	sqlserverBit         = regexp.MustCompile(`(?i)\bBIT\b`)
	sqlserverUID         = regexp.MustCompile(`(?i)\bUNIQUEIDENTIFIER\b`)
	sqlserverdboPrefix   = regexp.MustCompile("(?i)`dbo`\\.")
)

var sqlserverTypes = map[string]struct{}{
	"bigint": {}, "binary": {}, "bit": {}, "char": {}, "date": {}, "datetime": {},
	"datetime2": {}, "datetimeoffset": {}, "decimal": {}, "float": {}, "image": {},
	"int": {}, "money": {}, "nchar": {}, "ntext": {}, "numeric": {}, "nvarchar": {},
	"real": {}, "smalldatetime": {}, "smallint": {}, "smallmoney": {}, "sql_variant": {},
	"text": {}, "time": {}, "timestamp": {}, "tinyint": {}, "uniqueidentifier": {},
	"varbinary": {}, "varchar": {}, "xml": {},
}

// ParserSqlserver parses SQL Server DDL, including T-SQL identifiers and types.
func (p *Parser) ParserSqlserver(sql string) error {
	return p.ParserMysql(normalizeSQLServer(sql))
}

func normalizeSQLServer(sql string) string {
	sql = sqlserverGoBatch.ReplaceAllString(sql, "")
	sql = rewriteSQLServerBrackets(sql)
	sql = sqlserverdboPrefix.ReplaceAllString(sql, "")
	sql = sqlserverIdentity.ReplaceAllString(sql, "AUTO_INCREMENT")
	sql = sqlserverNVarcharMax.ReplaceAllString(sql, "TEXT")
	sql = sqlserverNVarchar.ReplaceAllString(sql, "VARCHAR(")
	sql = sqlserverNChar.ReplaceAllString(sql, "CHAR(")
	sql = sqlserverDatetime2.ReplaceAllString(sql, "DATETIME")
	sql = sqlserverBit.ReplaceAllString(sql, "TINYINT(1)")
	sql = sqlserverUID.ReplaceAllString(sql, "VARCHAR(36)")
	return sql
}

func rewriteSQLServerBrackets(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))

	inSingle := false
	inDouble := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
			b.WriteByte(ch)
		case ch == '"' && !inSingle:
			inDouble = !inDouble
			b.WriteByte(ch)
		case ch == '[' && !inSingle && !inDouble:
			end := strings.IndexByte(sql[i+1:], ']')
			if end < 0 {
				b.WriteByte(ch)
				continue
			}

			ident := sql[i+1 : i+1+end]
			if _, ok := sqlserverTypes[strings.ToLower(ident)]; ok {
				b.WriteString(ident)
			} else {
				b.WriteByte('`')
				b.WriteString(ident)
				b.WriteByte('`')
			}
			i += end + 1
		default:
			b.WriteByte(ch)
		}
	}

	return b.String()
}
