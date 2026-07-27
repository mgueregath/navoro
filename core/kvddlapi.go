package dbexplorer

import (
	"context"
	"fmt"
)

// KVCreateDatabase creates a new database on a key-value connection.
func (m *Manager) KVCreateDatabase(connID, name string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.CreateDatabase(context.Background(), name)
}

// KVDropDatabase drops a database on a key-value connection.
func (m *Manager) KVDropDatabase(connID, name string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DropDatabase(context.Background(), name)
}

// KVCreateContainer creates a new container (e.g. a Mongo collection) inside
// a database.
func (m *Manager) KVCreateContainer(connID, database, container string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.CreateContainer(context.Background(), database, container)
}

// KVDropContainer drops a container inside a database.
func (m *Manager) KVDropContainer(connID, database, container string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DropContainer(context.Background(), database, container)
}

// KVBackup generates a restorable NDJSON export of every key in database.
func (m *Manager) KVBackup(connID, database string) (string, error) {
	conn := m.getKV(connID)
	if conn == nil {
		return "", fmt.Errorf("connection not found")
	}
	return conn.driver.BackupDatabase(context.Background(), database)
}

// KVRestore parses an NDJSON export and replays it as SetValue calls,
// stopping at the first error.
func (m *Manager) KVRestore(connID, database, ndjson string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	entries, err := parseKVBackupNDJSON(ndjson)
	if err != nil {
		return err
	}
	ctx := context.Background()
	for _, e := range entries {
		if err := conn.driver.SetValue(ctx, database, e.Key, e.Value); err != nil {
			return fmt.Errorf("key %s: %w", e.Key, err)
		}
	}
	return nil
}
