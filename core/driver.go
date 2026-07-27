package dbexplorer

import (
	"context"
	"fmt"
	"net"
)

// DialFunc opens a raw TCP connection to addr. A nil DialFunc means "dial
// directly" (net.Dial); a non-nil one is typically an SSH tunnel
// (ssh.Client.Dial), but drivers never need to know which — that's the
// whole point of this abstraction.
type DialFunc func(network, addr string) (net.Conn, error)

// ConnParams are the network-driver connection parameters. File-based
// engines (SQLite) don't go through this — see ConnectSQLite/ConnectLocalSQLite.
type ConnParams struct {
	Host     string
	Port     int
	User     string
	Password string
	// Database is only required by engines with a single fixed
	// database/service per connection instead of a browsable list (Oracle:
	// service name: Firebird: database file path). Ignored by engines that
	// list databases dynamically (Postgres/MySQL/SQL Server/ClickHouse).
	Database string
	Dial     DialFunc // nil = direct net.Dial
}

// Driver is the interface each database engine implements once (postgres.go,
// mysql.go, sqlite.go, ...). Adding a new engine (Oracle, SQL Server, ...)
// means writing one new file that implements this interface and registers
// itself in init() — nothing else in this package changes.
type Driver interface {
	ListDatabases(ctx context.Context) ([]string, error)
	ListSchemas(ctx context.Context, database string) ([]string, error)
	ListTables(ctx context.Context, database, schema string) ([]string, error)
	GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error)
	GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error)
	GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error)
	Query(ctx context.Context, database, query string) QueryResult
	Close() error

	// CreateDatabase/DropDatabase/CreateSchema/DropSchema/CreateTable/
	// DropTable/BackupTable back the DDL/backup surface (core/ddl.go). Each
	// returns ErrUnsupported when the engine has no equivalent concept
	// (e.g. CreateSchema on MySQL, where schema IS the database) instead of
	// simulating a behavior the engine doesn't actually have. Capabilities
	// reports which of these are implemented so the frontend can show only
	// what applies to the connected engine.
	CreateDatabase(ctx context.Context, name string) error
	DropDatabase(ctx context.Context, name string) error
	CreateSchema(ctx context.Context, database, schema string) error
	DropSchema(ctx context.Context, database, schema string) error
	CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error
	DropTable(ctx context.Context, database, schema, table string) error
	BackupTable(ctx context.Context, database, schema, table string) (string, error)
	Capabilities() Capabilities
}

// NetDriverFactory constructs and connects a Driver for a network-based
// engine, verifying connectivity before returning (so callers get a real
// connection error immediately rather than on first use).
type NetDriverFactory func(ctx context.Context, id string, params ConnParams) (Driver, error)

var netDrivers = map[string]NetDriverFactory{}

// RegisterDriver registers a network-based engine under a normalized name
// (see NormalizeDbType). Called from each driver file's init().
func RegisterDriver(name string, factory NetDriverFactory) {
	netDrivers[name] = factory
}

func lookupDriver(name string) (NetDriverFactory, error) {
	factory, ok := netDrivers[name]
	if !ok {
		return nil, fmt.Errorf("tipo de base de datos no soportado: %s", name)
	}
	return factory, nil
}
