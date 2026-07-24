package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strings"
	"sync"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func init() {
	RegisterDriver("mysql", newMySQLDriver)
}

// mysqlDialRegistry lets each MySQLDriver instance use its own DialFunc
// (tunneled or direct) even though go-sql-driver/mysql only supports
// registering dial functions globally by network name. Each driver
// registers itself under its own connection ID and addresses connections as
// "<id>@<host:port>", exactly like the "condui-ssh" net.Dialer the previous
// (pre-adapter) implementation registered directly in manager.go — the trick
// now lives entirely inside this file instead of leaking into Manager.
var mysqlDialRegistry sync.Map // id string -> DialFunc

func init() {
	mysqldriver.RegisterDialContext("navoro-dial", func(ctx context.Context, addr string) (net.Conn, error) {
		at := strings.LastIndex(addr, "@")
		if at < 0 {
			return nil, fmt.Errorf("invalid navoro-dial addr: %s", addr)
		}
		id, realAddr := addr[:at], addr[at+1:]
		v, ok := mysqlDialRegistry.Load(id)
		if !ok {
			return nil, fmt.Errorf("no dialer registered for conn %s", id)
		}
		return v.(DialFunc)("tcp", realAddr)
	})
}

// MySQLDriver implements Driver for MySQL/MariaDB.
type MySQLDriver struct {
	id     string
	params ConnParams

	mu  sync.Mutex
	dbs map[string]*sql.DB // one *sql.DB per database name
}

func newMySQLDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	if params.Dial != nil {
		mysqlDialRegistry.Store(id, params.Dial)
	}
	d := &MySQLDriver{id: id, params: params, dbs: map[string]*sql.DB{}}
	db, err := d.db("")
	if err != nil {
		d.Close()
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *MySQLDriver) db(database string) (*sql.DB, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if db, ok := d.dbs[database]; ok {
		return db, nil
	}

	cfg := mysqldriver.NewConfig()
	cfg.User = d.params.User
	cfg.Passwd = d.params.Password
	if d.params.Dial != nil {
		cfg.Net = "navoro-dial"
		cfg.Addr = fmt.Sprintf("%s@127.0.0.1:%d", d.id, d.params.Port)
	} else {
		host := d.params.Host
		if host == "" {
			host = "127.0.0.1"
		}
		cfg.Net = "tcp"
		cfg.Addr = fmt.Sprintf("%s:%d", host, d.params.Port)
	}
	cfg.DBName = database
	cfg.ParseTime = true
	cfg.MultiStatements = true

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	d.dbs[database] = db
	return db, nil
}

func (d *MySQLDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SHOW DATABASES"))
}

func (d *MySQLDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	// MySQL has no separate schema concept: the database IS the schema.
	return []string{database}, nil
}

func (d *MySQLDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	return firstColumn(d.Query(ctx, database, "SHOW TABLES"))
}

func (d *MySQLDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT COLUMN_NAME, DATA_TYPE,
		       IF(IS_NULLABLE='YES','1','0'),
		       COALESCE(COLUMN_DEFAULT,''),
		       COLUMN_KEY
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=?
		ORDER BY ORDINAL_POSITION`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		var nullableStr string
		rows.Scan(&c.Name, &c.DataType, &nullableStr, &c.Default, &c.Key)
		c.Nullable = nullableStr == "1"
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *MySQLDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT INDEX_NAME, COLUMN_NAME, NON_UNIQUE
		FROM INFORMATION_SCHEMA.STATISTICS
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=?
		ORDER BY INDEX_NAME, SEQ_IN_INDEX`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// NON_UNIQUE comes back as an int, but our shared scanIndexes scans a
	// bool for the third column — MySQL's driver happily converts 0/1 into
	// bool via database/sql's default converter, so this just works.
	return scanIndexes(rows)
}

func (d *MySQLDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	db, err := d.db(database)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=? AND REFERENCED_TABLE_NAME IS NOT NULL`,
		database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *MySQLDriver) Query(ctx context.Context, database, query string) QueryResult {
	db, err := d.db(database)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	return execSQL(ctx, db, query)
}

func (d *MySQLDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, db := range d.dbs {
		db.Close()
	}
	mysqlDialRegistry.Delete(d.id)
	return nil
}
