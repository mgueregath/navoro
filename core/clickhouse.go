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

func (d *ClickHouseDriver) CreateDatabase(ctx context.Context, name string) error {
	_, err := d.db.ExecContext(ctx, "CREATE DATABASE "+backtickIdent(name))
	return err
}

func (d *ClickHouseDriver) DropDatabase(ctx context.Context, name string) error {
	_, err := d.db.ExecContext(ctx, "DROP DATABASE "+backtickIdent(name))
	return err
}

// CreateSchema/DropSchema are unsupported: ClickHouse has no schema level
// separate from the database (see ListSchemas above).
func (d *ClickHouseDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *ClickHouseDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *ClickHouseDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCreateTableSQL(backtickIdent(database)+"."+backtickIdent(table), columns, backtickIdent)
	if err != nil {
		return err
	}
	// ClickHouse requires an explicit table engine and has no real column-
	// level PRIMARY KEY constraint the way buildCreateTableSQL emits one for
	// SQL-ish engines; MergeTree with ORDER BY tuple() (no ordering key) is
	// the simplest engine that accepts arbitrary schemas without wiring the
	// declared PK into an actual ORDER BY (a real deployment would want to
	// pick that deliberately).
	stmt += "\nENGINE = MergeTree()\nORDER BY tuple()"
	_, err = d.db.ExecContext(ctx, stmt)
	return err
}

func (d *ClickHouseDriver) DropTable(ctx context.Context, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "DROP TABLE "+backtickIdent(database)+"."+backtickIdent(table))
	return err
}

func (d *ClickHouseDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := backtickIdent(database) + "." + backtickIdent(table)
	createStmt, err := buildCreateTableSQL(ref, colDefs, backtickIdent)
	if err != nil {
		return "", err
	}
	createStmt += "\nENGINE = MergeTree()\nORDER BY tuple()"
	var sb strings.Builder
	sb.WriteString(createStmt)
	sb.WriteString(";\n\n")

	result := d.Query(ctx, database, "SELECT * FROM "+ref)
	if result.Error != "" {
		return "", fmt.Errorf("%s", result.Error)
	}
	colNames := make([]string, len(cols))
	for i, c := range cols {
		colNames[i] = backtickIdent(c.Name)
	}
	for _, row := range result.Rows {
		vals := make([]string, len(row))
		for i, v := range row {
			vals[i] = sqlStringLiteral(v)
		}
		sb.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);\n", ref, strings.Join(colNames, ", "), strings.Join(vals, ", ")))
	}
	return sb.String(), nil
}

func (d *ClickHouseDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer via plain EXPLAIN. ClickHouse also has
// EXPLAIN PIPELINE/EXPLAIN ESTIMATE/EXPLAIN AST variants, but plain EXPLAIN
// (the query plan) is the generally useful default; analyze is ignored and
// always produces the same plain plan rather than guessing which of the
// alternate EXPLAIN kinds the caller actually wants.
func (d *ClickHouseDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	result := d.Query(ctx, database, "EXPLAIN "+query)
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// Stats implements StatsProvider via system.metrics/system.asynchronous_metrics
// plus total on-disk size across system.parts.
func (d *ClickHouseDriver) Stats(ctx context.Context) (EngineStats, error) {
	var queries, tcpConns float64
	_ = d.db.QueryRowContext(ctx, "SELECT value FROM system.metrics WHERE metric = 'Query'").Scan(&queries)
	_ = d.db.QueryRowContext(ctx, "SELECT value FROM system.metrics WHERE metric = 'TCPConnection'").Scan(&tcpConns)

	var totalBytes float64
	_ = d.db.QueryRowContext(ctx, "SELECT SUM(bytes_on_disk) FROM system.parts WHERE active").Scan(&totalBytes)

	return EngineStats{Metrics: []StatMetric{
		{Label: "Queries en ejecución", Value: queries, Unit: "count"},
		{Label: "Conexiones TCP", Value: tcpConns, Unit: "count"},
		{Label: "Tamaño en disco (parts activos)", Value: totalBytes / (1024 * 1024), Unit: "MB"},
	}}, nil
}

// ListSessions implements SessionManager via system.processes.
func (d *ClickHouseDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT query_id, user, address, COALESCE(current_database, ''), '',
		       query, toInt64(elapsed * 1000)
		FROM system.processes
		ORDER BY elapsed DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionInfo
	for rows.Next() {
		var s SessionInfo
		if err := rows.Scan(&s.ID, &s.User, &s.Client, &s.Database, &s.State, &s.Query, &s.DurationMs); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// KillSession implements SessionManager via KILL QUERY WHERE query_id = ...
func (d *ClickHouseDriver) KillSession(ctx context.Context, id string) error {
	_, err := d.db.ExecContext(ctx, "KILL QUERY WHERE query_id = "+sqlStringLiteral(id))
	return err
}

// ListUsers implements UserManager via system.users.
func (d *ClickHouseDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT name FROM system.users ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserInfo
	for rows.Next() {
		var u UserInfo
		if err := rows.Scan(&u.Name); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUser implements UserManager.
func (d *ClickHouseDriver) CreateUser(ctx context.Context, username, password string) error {
	_, err := d.db.ExecContext(ctx, "CREATE USER "+backtickIdent(username)+" IDENTIFIED BY "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager.
func (d *ClickHouseDriver) DropUser(ctx context.Context, username string) error {
	_, err := d.db.ExecContext(ctx, "DROP USER "+backtickIdent(username))
	return err
}

// clickhousePrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func clickhousePrivilegeScope(database, table string) string {
	db := "*"
	if database != "" {
		db = backtickIdent(database)
	}
	tbl := "*"
	if table != "" {
		tbl = backtickIdent(table)
	}
	return db + "." + tbl
}

// GrantPrivilege implements UserManager (schema is ignored — ClickHouse has
// no schema level separate from the database, see ListSchemas above).
func (d *ClickHouseDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "GRANT "+privilege+" ON "+clickhousePrivilegeScope(database, table)+" TO "+backtickIdent(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *ClickHouseDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "REVOKE "+privilege+" ON "+clickhousePrivilegeScope(database, table)+" FROM "+backtickIdent(username))
	return err
}

func (d *ClickHouseDriver) Close() error {
	return d.db.Close()
}
