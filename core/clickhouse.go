package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strings"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"
)

func init() {
	RegisterDriver("clickhouse", newClickHouseDriver)
}

// ClickHouseDriver implements Driver for ClickHouse. ClickHouse has no
// separate schema level (a "database" already is the unit tables live in),
// so ListSchemas returns a single value and the sidebar collapses it — same
// as MySQL. It also has no foreign key constraints at all, so
// GetForeignKeys always returns an empty slice.
type ClickHouseDriver struct {
	db *sql.DB
}

func newClickHouseDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	opts := &clickhouse.Options{
		Addr: []string{fmt.Sprintf("%s:%d", host, params.Port)},
		Auth: clickhouse.Auth{Username: params.User, Password: params.Password},
	}
	if params.Dial != nil {
		opts.DialContext = func(ctx context.Context, addr string) (net.Conn, error) {
			return params.Dial("tcp", addr)
		}
	}
	db := clickhouse.OpenDB(opts)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &ClickHouseDriver{db: db}, nil
}

func (d *ClickHouseDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT name FROM system.databases ORDER BY name"))
}

func (d *ClickHouseDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{database}, nil
}

func (d *ClickHouseDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		"SELECT name FROM system.tables WHERE database = ? ORDER BY name", database)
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

func (d *ClickHouseDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT name, type, default_expression,
		       CASE WHEN is_in_primary_key = 1 THEN 'PK' ELSE '' END
		FROM system.columns
		WHERE database = ? AND table = ?
		ORDER BY position`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		if err := rows.Scan(&c.Name, &c.DataType, &c.Default, &c.Key); err != nil {
			return nil, err
		}
		// ClickHouse has no separate "nullable" flag column — a column is
		// nullable iff its type is wrapped in Nullable(...).
		c.Nullable = strings.HasPrefix(c.DataType, "Nullable(")
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *ClickHouseDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT name, expr FROM system.data_skipping_indices WHERE database = ? AND table = ?`,
		database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Index
	for rows.Next() {
		var name, expr string
		if err := rows.Scan(&name, &expr); err != nil {
			return nil, err
		}
		out = append(out, Index{Name: name, Columns: []string{expr}})
	}
	return out, rows.Err()
}

func (d *ClickHouseDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	// ClickHouse has no foreign key constraints.
	return nil, nil
}

func (d *ClickHouseDriver) Query(ctx context.Context, database, query string) QueryResult {
	if database != "" {
		if _, err := d.db.ExecContext(ctx, "USE "+database); err != nil {
			return QueryResult{Error: err.Error()}
		}
	}
	return execSQL(ctx, d.db, query)
}

func (d *ClickHouseDriver) Close() error {
	return d.db.Close()
}
