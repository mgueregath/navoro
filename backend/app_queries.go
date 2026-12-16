package backend

import core "github.com/mgueregath/navoro/core"

// DbDisconnect closes all driver connections and cleans up resources.
func (a *App) DbDisconnect(connID string) {
	a.manager.Disconnect(connID)
}

// DbListDatabases returns available databases for an open connection.
func (a *App) DbListDatabases(connID string) ([]string, error) {
	return a.manager.ListDatabases(connID)
}

// DbListSchemas returns schemas for a given database.
func (a *App) DbListSchemas(connID, database string) ([]string, error) {
	return a.manager.ListSchemas(connID, database)
}

// DbListTables returns tables for a database/schema.
func (a *App) DbListTables(connID, database, schema string) ([]string, error) {
	return a.manager.ListTables(connID, database, schema)
}

// DbGetColumns returns column metadata for a table.
func (a *App) DbGetColumns(connID, database, schema, table string) ([]core.QueryColumn, error) {
	return a.manager.GetColumns(connID, database, schema, table)
}

// DbQuery executes arbitrary SQL and returns the result.
func (a *App) DbQuery(connID, database, query string) (core.QueryResult, error) {
	return a.manager.Query(connID, database, query)
}

// DbGetIndexes returns index metadata for a table.
func (a *App) DbGetIndexes(connID, database, schema, table string) ([]core.Index, error) {
	return a.manager.GetIndexes(connID, database, schema, table)
}

// DbGetForeignKeys returns foreign key columns for a table.
func (a *App) DbGetForeignKeys(connID, database, schema, table string) ([]core.ForeignKey, error) {
	return a.manager.GetForeignKeys(connID, database, schema, table)
}

// KVListDatabases returns the key-value engine's databases (Redis: numbered
// DBs that have keys).
func (a *App) KVListDatabases(connID string) ([]string, error) {
	return a.manager.KVListDatabases(connID)
}

// KVListKeys returns keys matching pattern ("" = "*") in a database.
func (a *App) KVListKeys(connID, database, pattern string) ([]string, error) {
	return a.manager.KVListKeys(connID, database, pattern)
}

// KVGetValue returns a single key's type/TTL/value.
func (a *App) KVGetValue(connID, database, key string) (core.KVValue, error) {
	return a.manager.KVGetValue(connID, database, key)
}

// KVSetValue sets a string key's value.
func (a *App) KVSetValue(connID, database, key, value string) error {
	return a.manager.KVSetValue(connID, database, key, value)
}

// KVDeleteKey deletes a key.
func (a *App) KVDeleteKey(connID, database, key string) error {
	return a.manager.KVDeleteKey(connID, database, key)
}
