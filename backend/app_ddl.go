package backend

import core "github.com/mgueregath/navoro/core"

// DbCapabilities reports which DDL/backup operations the connection's
// engine supports (relational or key-value).
func (a *App) DbCapabilities(connID string) (core.Capabilities, error) {
	return a.manager.Capabilities(connID)
}

// DbCreateDatabase creates a new database.
func (a *App) DbCreateDatabase(connID, name string) error {
	return a.manager.CreateDatabase(connID, name)
}

// DbDropDatabase drops a database.
func (a *App) DbDropDatabase(connID, name string) error {
	return a.manager.DropDatabase(connID, name)
}

// DbCreateSchema creates a new schema inside a database.
func (a *App) DbCreateSchema(connID, database, schema string) error {
	return a.manager.CreateSchema(connID, database, schema)
}

// DbDropSchema drops a schema inside a database.
func (a *App) DbDropSchema(connID, database, schema string) error {
	return a.manager.DropSchema(connID, database, schema)
}

// DbCreateTable creates a new table.
func (a *App) DbCreateTable(connID, database, schema, table string, columns []core.ColumnDef) error {
	return a.manager.CreateTable(connID, database, schema, table, columns)
}

// DbDropTable drops a table.
func (a *App) DbDropTable(connID, database, schema, table string) error {
	return a.manager.DropTable(connID, database, schema, table)
}

// DbBackup generates a restorable script for a table/schema/database.
func (a *App) DbBackup(connID, database, schema, table, scope string) (string, error) {
	return a.manager.Backup(connID, database, schema, table, scope)
}

// DbRestore replays a backup script against database.
func (a *App) DbRestore(connID, database, script string) error {
	return a.manager.Restore(connID, database, script)
}

// KVCreateDatabase creates a new database on a key-value connection.
func (a *App) KVCreateDatabase(connID, name string) error {
	return a.manager.KVCreateDatabase(connID, name)
}

// KVDropDatabase drops a database on a key-value connection.
func (a *App) KVDropDatabase(connID, name string) error {
	return a.manager.KVDropDatabase(connID, name)
}

// KVCreateContainer creates a new container (e.g. a Mongo collection).
func (a *App) KVCreateContainer(connID, database, container string) error {
	return a.manager.KVCreateContainer(connID, database, container)
}

// KVDropContainer drops a container.
func (a *App) KVDropContainer(connID, database, container string) error {
	return a.manager.KVDropContainer(connID, database, container)
}

// KVBackup generates a restorable NDJSON export of a database.
func (a *App) KVBackup(connID, database string) (string, error) {
	return a.manager.KVBackup(connID, database)
}

// KVRestore replays an NDJSON export against a database.
func (a *App) KVRestore(connID, database, ndjson string) error {
	return a.manager.KVRestore(connID, database, ndjson)
}
