package dbexplorer

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func init() {
	RegisterDriver("postgresql", newPostgresDriver)
}

// PostgresDriver implements Driver for PostgreSQL/TimescaleDB.
type PostgresDriver struct {
	params ConnParams

	mu    sync.Mutex
	pools map[string]*pgxpool.Pool // one pool per database name
}

func newPostgresDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	d := &PostgresDriver{params: params, pools: map[string]*pgxpool.Pool{}}
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *PostgresDriver) pool(ctx context.Context, database string) (*pgxpool.Pool, error) {
	if database == "" {
		database = "postgres"
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if p, ok := d.pools[database]; ok {
		return p, nil
	}

	host := d.params.Host
	if host == "" {
		// Tunneled mode: the DB is assumed to run on the SSH server's own
		// localhost (classic "ssh into the db host" setup).
		host = "127.0.0.1"
	}
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		host, d.params.Port, d.params.User, d.params.Password, database))
	if err != nil {
		return nil, err
	}
	if d.params.Dial != nil {
		cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.params.Dial(network, addr)
		}
	}
	cfg.MaxConns = 4

	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	d.pools[database] = p
	return p, nil
}

func (d *PostgresDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "postgres",
		"SELECT datname FROM pg_database WHERE datistemplate=false ORDER BY datname"))
}

func (d *PostgresDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return firstColumn(d.Query(ctx, database,
		`SELECT schema_name FROM information_schema.schemata
		 WHERE schema_name NOT IN ('pg_catalog','information_schema','pg_toast')
		   AND schema_name NOT LIKE 'pg_temp%' AND schema_name NOT LIKE 'pg_toast_temp%'
		 ORDER BY schema_name`))
}

func (d *PostgresDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema=$1 AND table_type='BASE TABLE'
		 ORDER BY table_name`, schema)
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

func (d *PostgresDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT c.column_name, c.data_type,
		       c.is_nullable='YES',
		       COALESCE(c.column_default,''),
		       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM information_schema.columns c
		LEFT JOIN (
		    SELECT kcu.column_name
		    FROM information_schema.table_constraints tc
		    JOIN information_schema.key_column_usage kcu
		      ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema
		    WHERE tc.constraint_type='PRIMARY KEY'
		      AND tc.table_schema=$1 AND tc.table_name=$2
		) pk ON c.column_name=pk.column_name
		WHERE c.table_schema=$1 AND c.table_name=$2
		ORDER BY c.ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		rows.Scan(&c.Name, &c.DataType, &c.Nullable, &c.Default, &c.Key)
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *PostgresDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT i.relname, a.attname, ix.indisunique
		FROM pg_class t
		JOIN pg_index ix ON t.oid = ix.indrelid
		JOIN pg_class i ON i.oid = ix.indexrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = ANY(ix.indkey)
		WHERE t.relname = $2 AND n.nspname = $1
		ORDER BY i.relname, array_position(ix.indkey, a.attnum)`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIndexes(rows)
}

func (d *PostgresDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT tc.constraint_name, kcu.column_name, ccu.table_name, ccu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage ccu
		  ON tc.constraint_name = ccu.constraint_name AND tc.table_schema = ccu.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = $1 AND tc.table_name = $2`,
		schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *PostgresDriver) Query(ctx context.Context, database, query string) QueryResult {
	pool, err := d.pool(ctx, database)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	defer rows.Close()

	var res QueryResult
	for _, fd := range rows.FieldDescriptions() {
		res.Columns = append(res.Columns, fd.Name)
	}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			break
		}
		row := make([]string, len(vals))
		for i, v := range vals {
			if v == nil {
				row[i] = ""
			} else {
				switch t := v.(type) {
				case []byte:
					row[i] = string(t)
				case time.Time:
					row[i] = t.Format(time.RFC3339)
				default:
					row[i] = fmt.Sprintf("%v", t)
				}
			}
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{Error: err.Error()}
	}
	res.RowCount = len(res.Rows)
	return res
}

func (d *PostgresDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.pools {
		p.Close()
	}
	return nil
}
