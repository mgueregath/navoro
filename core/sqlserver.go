package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"sync"

	mssql "github.com/microsoft/go-mssqldb"
)

func init() {
	RegisterDriver("sqlserver", newSQLServerDriver)
}

// tunnelDialer adapts a DialFunc to mssql.Dialer.
type tunnelDialer struct{ dial DialFunc }

func (d tunnelDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d.dial(network, addr)
}

// SQLServerDriver implements Driver for Microsoft SQL Server / Azure SQL.
// Schemas are real here (dbo, plus any custom schema), so the sidebar's
// "collapse when there's only one schema" rule naturally shows them.
type SQLServerDriver struct {
	params ConnParams

	mu  sync.Mutex
	dbs map[string]*sql.DB // one *sql.DB per database name
}

func newSQLServerDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	d := &SQLServerDriver{params: params, dbs: map[string]*sql.DB{}}
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *SQLServerDriver) db(database string) (*sql.DB, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if db, ok := d.dbs[database]; ok {
		return db, nil
	}

	host := d.params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	dsn := fmt.Sprintf("sqlserver://%s:%s@%s:%d?database=%s&encrypt=disable",
		d.params.User, d.params.Password, host, d.params.Port, database)

	connector, err := mssql.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	if d.params.Dial != nil {
		connector.Dialer = tunnelDialer{dial: d.params.Dial}
	}

	db := sql.OpenDB(connector)
	d.dbs[database] = db
	return db, nil
}

func (d *SQLServerDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT name FROM sys.databases WHERE database_id > 4 ORDER BY name"))
}

func (d *SQLServerDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return firstColumn(d.Query(ctx, database,
		`SELECT schema_name FROM information_schema.schemata
		 WHERE schema_name NOT IN ('sys','INFORMATION_SCHEMA','db_owner','db_accessadmin',
		   'db_securityadmin','db_ddladmin','db_backupoperator','db_datareader',
		   'db_datawriter','db_denydatareader','db_denydatawriter')
		 ORDER BY schema_name`))
}

func (d *SQLServerDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema=@p1 AND table_type='BASE TABLE' ORDER BY table_name`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (d *SQLServerDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT c.column_name, c.data_type,
		       CASE WHEN c.is_nullable='YES' THEN 1 ELSE 0 END,
		       COALESCE(c.column_default,''),
		       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM information_schema.columns c
		LEFT JOIN (
		    SELECT kcu.column_name
		    FROM information_schema.table_constraints tc
		    JOIN information_schema.key_column_usage kcu
		      ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema
		    WHERE tc.constraint_type='PRIMARY KEY'
		      AND tc.table_schema=@p1 AND tc.table_name=@p2
		) pk ON c.column_name=pk.column_name
		WHERE c.table_schema=@p1 AND c.table_name=@p2
		ORDER BY c.ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		var nullable int
		rows.Scan(&c.Name, &c.DataType, &nullable, &c.Default, &c.Key)
		c.Nullable = nullable == 1
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *SQLServerDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT i.name, c.name, i.is_unique
		FROM sys.indexes i
		JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
		JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		JOIN sys.tables t ON t.object_id = i.object_id
		JOIN sys.schemas s ON s.schema_id = t.schema_id
		WHERE t.name = @p2 AND s.name = @p1 AND i.name IS NOT NULL
		ORDER BY i.name, ic.key_ordinal`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIndexes(rows)
}

func (d *SQLServerDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT fk.name, c1.name, t2.name, c2.name
		FROM sys.foreign_keys fk
		JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
		JOIN sys.columns c1 ON c1.object_id = fkc.parent_object_id AND c1.column_id = fkc.parent_column_id
		JOIN sys.columns c2 ON c2.object_id = fkc.referenced_object_id AND c2.column_id = fkc.referenced_column_id
		JOIN sys.tables t1 ON t1.object_id = fkc.parent_object_id
		JOIN sys.tables t2 ON t2.object_id = fkc.referenced_object_id
		JOIN sys.schemas s ON s.schema_id = t1.schema_id
		WHERE t1.name = @p2 AND s.name = @p1`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *SQLServerDriver) Query(ctx context.Context, database, query string) QueryResult {
	db, err := d.db(database)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	return execSQL(ctx, db, query)
}

func (d *SQLServerDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, db := range d.dbs {
		db.Close()
	}
	return nil
}
