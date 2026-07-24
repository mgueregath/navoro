package dbexplorer

import (
	"context"
	"database/sql"

	sf "github.com/snowflakedb/gosnowflake"
)

func init() {
	RegisterDriver("snowflake", newSnowflakeDriver)
}

// SnowflakeDriver implements Driver for Snowflake. Snowflake is a cloud
// data warehouse reached over HTTPS by account identifier, not host:port —
// ConnParams.Host is repurposed as the account identifier, and
// ConnParams.Database as the initial database. It's always accessed
// directly over the internet (never via an on-prem SSH tunnel), so
// ConnParams.Dial is not supported/used here.
type SnowflakeDriver struct {
	db *sql.DB
}

func newSnowflakeDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	dsn, err := sf.DSN(&sf.Config{
		Account:  params.Host,
		User:     params.User,
		Password: params.Password,
		Database: params.Database,
	})
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("snowflake", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &SnowflakeDriver{db: db}, nil
}

func (d *SnowflakeDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT database_name FROM information_schema.databases ORDER BY database_name"))
}

func (d *SnowflakeDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT schema_name FROM information_schema.schemata WHERE catalog_name = ? ORDER BY schema_name`, database)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *SnowflakeDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_catalog = ? AND table_schema = ? AND table_type = 'BASE TABLE'
		 ORDER BY table_name`, database, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *SnowflakeDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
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
		      AND tc.table_catalog=? AND tc.table_schema=? AND tc.table_name=?
		) pk ON pk.column_name = c.column_name
		WHERE c.table_catalog=? AND c.table_schema=? AND c.table_name=?
		ORDER BY c.ordinal_position`, database, schema, table, database, schema, table)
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

func (d *SnowflakeDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	// Snowflake has no traditional secondary indexes (it uses automatic
	// micro-partition pruning instead) — nothing meaningful to list.
	return nil, nil
}

func (d *SnowflakeDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT fk.constraint_name, fk.column_name, pk.table_name, pk.column_name
		FROM information_schema.key_column_usage fk
		JOIN information_schema.referential_constraints rc
		  ON rc.constraint_name = fk.constraint_name AND rc.constraint_schema = fk.table_schema
		JOIN information_schema.key_column_usage pk
		  ON pk.constraint_name = rc.unique_constraint_name AND pk.constraint_schema = rc.unique_constraint_schema
		WHERE fk.table_catalog = ? AND fk.table_schema = ? AND fk.table_name = ?`,
		database, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *SnowflakeDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

func (d *SnowflakeDriver) Close() error {
	return d.db.Close()
}
