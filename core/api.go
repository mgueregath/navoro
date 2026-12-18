package dbexplorer

import (
	"context"
	"fmt"
)

// ListDatabases returns available databases for an open connection.
func (m *Manager) ListDatabases(connID string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.ListDatabases(context.Background())
}

// ListSchemas returns schemas for a given database.
func (m *Manager) ListSchemas(connID, database string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.ListSchemas(context.Background(), database)
}

// ListTables returns tables for a database/schema.
func (m *Manager) ListTables(connID, database, schema string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.ListTables(context.Background(), database, schema)
}

// GetColumns returns column metadata for a table.
func (m *Manager) GetColumns(connID, database, schema, table string) ([]QueryColumn, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.GetColumns(context.Background(), database, schema, table)
}

// GetIndexes returns index metadata for a table.
func (m *Manager) GetIndexes(connID, database, schema, table string) ([]Index, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.GetIndexes(context.Background(), database, schema, table)
}

// GetForeignKeys returns foreign key columns for a table.
func (m *Manager) GetForeignKeys(connID, database, schema, table string) ([]ForeignKey, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.GetForeignKeys(context.Background(), database, schema, table)
}

// Query executes arbitrary SQL and returns the result.
func (m *Manager) Query(connID, database, query string) (QueryResult, error) {
	return m.QueryContext(context.Background(), connID, database, query)
}

func (m *Manager) QueryContext(ctx context.Context, connID, database, query string) (QueryResult, error) {
	conn := m.get(connID)
	if conn == nil {
		return QueryResult{Error: "connection not found"}, nil
	}
	result := conn.driver.Query(ctx, database, query)
	if result.Error == "" {
		if err := conn.syncSQLite(); err != nil {
			result.Error = err.Error()
		}
	}
	return result, nil
}
