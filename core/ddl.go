package dbexplorer

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupported is returned by Driver/KVDriver methods for operations that
// don't map onto a given engine (e.g. CreateSchema on MySQL, where schema
// IS the database) instead of faking a behavior the engine doesn't have.
var ErrUnsupported = errors.New("operación no soportada por este motor")

// ColumnDef describes one column of a table to be created via CreateTable.
type ColumnDef struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Nullable   bool   `json:"nullable"`
	PrimaryKey bool   `json:"primaryKey"`
	Default    string `json:"default"`
}

// Capabilities declares which DDL/backup operations a connected engine
// supports, so the frontend can show only the operations that make sense
// for the engine currently in use instead of offering something that would
// always fail or that would have to be faked with a workaround.
type Capabilities struct {
	CreateDatabase bool `json:"createDatabase"`
	DropDatabase   bool `json:"dropDatabase"`
	CreateSchema   bool `json:"createSchema"`
	DropSchema     bool `json:"dropSchema"`
	CreateTable    bool `json:"createTable"`
	DropTable      bool `json:"dropTable"`
	Backup         bool `json:"backup"`
	Restore        bool `json:"restore"`

	// Explain/Stats/Sessions/Users are computed by Manager.Capabilities via
	// type-assertion against the optional interfaces in
	// core/observability.go — no adapter sets these fields itself.
	Explain  bool `json:"explain"`
	Stats    bool `json:"stats"`
	Sessions bool `json:"sessions"`
	Users    bool `json:"users"`
}

// quoteIdent quotes an identifier for engines using double-quote identifier
// quoting (Postgres, Snowflake, SQL Server bracket-alternative, Oracle, ...),
// escaping any embedded quote so callers can safely interpolate user-provided
// names into DDL text.
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// backtickIdent quotes an identifier MySQL/ClickHouse-style.
func backtickIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// buildCreateTableSQL renders a `CREATE TABLE` statement from ColumnDefs
// using the given identifier quoting function — shared by every SQL-ish
// adapter so column/PK syntax stays consistent across engines.
func buildCreateTableSQL(tableRef string, columns []ColumnDef, quote func(string) string) (string, error) {
	if len(columns) == 0 {
		return "", fmt.Errorf("la tabla debe tener al menos una columna")
	}
	var defs []string
	var pk []string
	for _, c := range columns {
		if c.Name == "" || c.Type == "" {
			return "", fmt.Errorf("cada columna requiere nombre y tipo")
		}
		def := quote(c.Name) + " " + c.Type
		if !c.Nullable {
			def += " NOT NULL"
		}
		if c.Default != "" {
			def += " DEFAULT " + c.Default
		}
		defs = append(defs, def)
		if c.PrimaryKey {
			pk = append(pk, quote(c.Name))
		}
	}
	if len(pk) > 0 {
		defs = append(defs, "PRIMARY KEY ("+strings.Join(pk, ", ")+")")
	}
	return fmt.Sprintf("CREATE TABLE %s (\n  %s\n)", tableRef, strings.Join(defs, ",\n  ")), nil
}

// sqlStringLiteral renders v as a single-quoted SQL string literal, escaping
// embedded quotes — used by BackupTable implementations to render INSERT
// values.
func sqlStringLiteral(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}
