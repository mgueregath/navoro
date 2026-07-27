package dbexplorer

import (
	"context"
	"fmt"
	"strings"
)

// CreateDatabase creates a new database on the given connection.
func (m *Manager) CreateDatabase(connID, name string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.CreateDatabase(context.Background(), name)
}

// DropDatabase drops a database on the given connection.
func (m *Manager) DropDatabase(connID, name string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DropDatabase(context.Background(), name)
}

// CreateSchema creates a new schema inside a database.
func (m *Manager) CreateSchema(connID, database, schema string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.CreateSchema(context.Background(), database, schema)
}

// DropSchema drops a schema inside a database.
func (m *Manager) DropSchema(connID, database, schema string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DropSchema(context.Background(), database, schema)
}

// CreateTable creates a new table (database → schema → table).
func (m *Manager) CreateTable(connID, database, schema, table string, columns []ColumnDef) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.CreateTable(context.Background(), database, schema, table, columns)
}

// DropTable drops a table.
func (m *Manager) DropTable(connID, database, schema, table string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DropTable(context.Background(), database, schema, table)
}

// Capabilities reports which DDL/backup operations the connection's engine
// supports — works for both relational (Driver) and key-value (KVDriver)
// connections, whichever connID resolves to.
func (m *Manager) Capabilities(connID string) (Capabilities, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return Capabilities{}, fmt.Errorf("connection not found")
	}
	var caps Capabilities
	switch d := driver.(type) {
	case Driver:
		caps = d.Capabilities()
	case KVDriver:
		caps = d.Capabilities()
	}
	if _, ok := driver.(Explainer); ok {
		caps.Explain = true
	}
	if _, ok := driver.(StatsProvider); ok {
		caps.Stats = true
	}
	if _, ok := driver.(SessionManager); ok {
		caps.Sessions = true
	}
	if _, ok := driver.(UserManager); ok {
		caps.Users = true
	}
	return caps, nil
}

// driverFor resolves connID to its underlying driver value (Driver or
// KVDriver, whichever this connID is) as a plain interface{}, so callers can
// type-assert it against the optional observability interfaces
// (core/observability.go) without caring which connection kind it is.
func (m *Manager) driverFor(connID string) (interface{}, bool) {
	if conn := m.get(connID); conn != nil {
		return conn.driver, true
	}
	if conn := m.getKV(connID); conn != nil {
		return conn.driver, true
	}
	return nil, false
}

// Backup generates a restorable script for a table, an entire schema (every
// table in it), or an entire database (every schema and table in it),
// depending on scope ("table" | "schema" | "database").
func (m *Manager) Backup(connID, database, schema, table, scope string) (string, error) {
	conn := m.get(connID)
	if conn == nil {
		return "", fmt.Errorf("connection not found")
	}
	ctx := context.Background()

	switch scope {
	case "table":
		return conn.driver.BackupTable(ctx, database, schema, table)
	case "schema":
		tables, err := conn.driver.ListTables(ctx, database, schema)
		if err != nil {
			return "", err
		}
		var sb strings.Builder
		for _, t := range tables {
			script, err := conn.driver.BackupTable(ctx, database, schema, t)
			if err != nil {
				return "", fmt.Errorf("tabla %s: %w", t, err)
			}
			sb.WriteString(script)
			sb.WriteString("\n")
		}
		return sb.String(), nil
	case "database":
		schemas, err := conn.driver.ListSchemas(ctx, database)
		if err != nil {
			return "", err
		}
		var sb strings.Builder
		for _, s := range schemas {
			tables, err := conn.driver.ListTables(ctx, database, s)
			if err != nil {
				return "", fmt.Errorf("schema %s: %w", s, err)
			}
			for _, t := range tables {
				script, err := conn.driver.BackupTable(ctx, database, s, t)
				if err != nil {
					return "", fmt.Errorf("tabla %s.%s: %w", s, t, err)
				}
				sb.WriteString(script)
				sb.WriteString("\n")
			}
		}
		return sb.String(), nil
	default:
		return "", fmt.Errorf("scope inválido: %s", scope)
	}
}

// Restore splits a backup script into statements and replays them
// sequentially against database, stopping at the first error.
func (m *Manager) Restore(connID, database, script string) error {
	conn := m.get(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	for _, stmt := range splitSQLStatements(script) {
		result := conn.driver.Query(context.Background(), database, stmt)
		if result.Error != "" {
			return fmt.Errorf("%s\n  en: %s", result.Error, stmt)
		}
	}
	return nil
}

// splitSQLStatements splits a semicolon-terminated SQL script into
// individual statements, ignoring semicolons inside single-quoted string
// literals (doubled '' escapes stay inside the same literal).
func splitSQLStatements(script string) []string {
	var stmts []string
	var cur strings.Builder
	inString := false
	for i := 0; i < len(script); i++ {
		c := script[i]
		cur.WriteByte(c)
		switch {
		case c == '\'':
			inString = !inString
		case c == ';' && !inString:
			if s := strings.TrimSpace(cur.String()); s != ";" && s != "" {
				stmts = append(stmts, strings.TrimSuffix(s, ";"))
			}
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}
