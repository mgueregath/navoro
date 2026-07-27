package dbexplorer

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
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
				case [16]byte:
					// pgx's default type map decodes a `uuid` column into a
					// raw 16-byte array rather than a string — without this
					// case it falls through to "%v", printing as a literal
					// "[1 171 69 ...]" byte list instead of a UUID.
					row[i] = formatUUID(t)
				case pgtype.Numeric:
					// Likewise, `numeric`/`decimal` columns decode into this
					// struct (Int *big.Int, Exp, NaN, ...) — "%v" printed its
					// raw fields (e.g. "{1500000 -2 false finite true}")
					// instead of "15000.00". Value() renders pgx's own
					// canonical text encoding of the number.
					if s, err := t.Value(); err == nil && s != nil {
						row[i] = fmt.Sprintf("%v", s)
					}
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

func (d *PostgresDriver) CreateDatabase(ctx context.Context, name string) error {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "CREATE DATABASE "+quoteIdent(name))
	return err
}

func (d *PostgresDriver) DropDatabase(ctx context.Context, name string) error {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return err
	}
	d.mu.Lock()
	if p, ok := d.pools[name]; ok {
		p.Close()
		delete(d.pools, name)
	}
	d.mu.Unlock()
	_, err = pool.Exec(ctx, "DROP DATABASE "+quoteIdent(name))
	return err
}

func (d *PostgresDriver) CreateSchema(ctx context.Context, database, schema string) error {
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "CREATE SCHEMA "+quoteIdent(schema))
	return err
}

func (d *PostgresDriver) DropSchema(ctx context.Context, database, schema string) error {
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "DROP SCHEMA "+quoteIdent(schema)+" CASCADE")
	return err
}

func (d *PostgresDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	stmt, err := buildCreateTableSQL(quoteIdent(schema)+"."+quoteIdent(table), columns, quoteIdent)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, stmt)
	return err
}

func (d *PostgresDriver) DropTable(ctx context.Context, database, schema, table string) error {
	if schema == "" {
		schema = "public"
	}
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "DROP TABLE "+quoteIdent(schema)+"."+quoteIdent(table))
	return err
}

func (d *PostgresDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	if schema == "" {
		schema = "public"
	}
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := quoteIdent(schema) + "." + quoteIdent(table)
	createStmt, err := buildCreateTableSQL(ref, colDefs, quoteIdent)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(createStmt)
	sb.WriteString(";\n\n")

	result := d.Query(ctx, database, "SELECT * FROM "+ref)
	if result.Error != "" {
		return "", fmt.Errorf("%s", result.Error)
	}
	colNames := make([]string, len(cols))
	for i, c := range cols {
		colNames[i] = quoteIdent(c.Name)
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

func (d *PostgresDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: true, DropSchema: true,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer.
func (d *PostgresDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	prefix := "EXPLAIN "
	if analyze {
		prefix = "EXPLAIN (ANALYZE, FORMAT TEXT) "
	}
	result := d.Query(ctx, database, prefix+query)
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// Stats implements StatsProvider — a snapshot of pg_stat_database (scoped
// to the given database) plus a server-wide connection count.
func (d *PostgresDriver) Stats(ctx context.Context) (EngineStats, error) {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return EngineStats{}, err
	}
	var numBackends, xactCommit, xactRollback, blksHit, blksRead, tempFiles int64
	var dbSize int64
	row := pool.QueryRow(ctx, `
		SELECT numbackends, xact_commit, xact_rollback, blks_hit, blks_read, temp_files,
		       pg_database_size(datname)
		FROM pg_stat_database WHERE datname = current_database()`)
	_ = row.Scan(&numBackends, &xactCommit, &xactRollback, &blksHit, &blksRead, &tempFiles, &dbSize)

	var totalConns int64
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity").Scan(&totalConns)

	hitRatio := 0.0
	if blksHit+blksRead > 0 {
		hitRatio = float64(blksHit) / float64(blksHit+blksRead) * 100
	}

	return EngineStats{Metrics: []StatMetric{
		{Label: "Conexiones activas (servidor)", Value: float64(totalConns), Unit: "count"},
		{Label: "Conexiones a esta BD", Value: float64(numBackends), Unit: "count"},
		{Label: "Tamaño de la BD", Value: float64(dbSize) / (1024 * 1024), Unit: "MB"},
		{Label: "Cache hit ratio", Value: hitRatio, Unit: "%"},
		{Label: "Commits", Value: float64(xactCommit), Unit: "count"},
		{Label: "Rollbacks", Value: float64(xactRollback), Unit: "count"},
		{Label: "Archivos temporales", Value: float64(tempFiles), Unit: "count"},
	}}, nil
}

// ListSessions implements SessionManager via pg_stat_activity.
func (d *PostgresDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT pid::text, COALESCE(usename,''), COALESCE(client_addr::text,''),
		       COALESCE(datname,''), COALESCE(state,''), COALESCE(query,''),
		       COALESCE(EXTRACT(EPOCH FROM (clock_timestamp() - query_start)) * 1000, 0)
		FROM pg_stat_activity
		WHERE pid <> pg_backend_pid()
		ORDER BY query_start DESC NULLS LAST`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionInfo
	for rows.Next() {
		var s SessionInfo
		var durationMs float64
		if err := rows.Scan(&s.ID, &s.User, &s.Client, &s.Database, &s.State, &s.Query, &durationMs); err != nil {
			return nil, err
		}
		s.DurationMs = int64(durationMs)
		out = append(out, s)
	}
	return out, rows.Err()
}

// KillSession implements SessionManager via pg_terminate_backend.
func (d *PostgresDriver) KillSession(ctx context.Context, id string) error {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "SELECT pg_terminate_backend($1::int)", id)
	return err
}

// ListUsers implements UserManager via pg_roles.
func (d *PostgresDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT r.rolname, r.rolsuper,
		       COALESCE(array_agg(m.rolname) FILTER (WHERE m.rolname IS NOT NULL), '{}')
		FROM pg_roles r
		LEFT JOIN pg_auth_members am ON am.member = r.oid
		LEFT JOIN pg_roles m ON m.oid = am.roleid
		WHERE r.rolname NOT LIKE 'pg\_%'
		GROUP BY r.rolname, r.rolsuper
		ORDER BY r.rolname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserInfo
	for rows.Next() {
		var u UserInfo
		if err := rows.Scan(&u.Name, &u.Superuser, &u.Roles); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUser implements UserManager via CREATE ROLE ... LOGIN.
func (d *PostgresDriver) CreateUser(ctx context.Context, username, password string) error {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "CREATE ROLE "+quoteIdent(username)+" LOGIN PASSWORD "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager via DROP ROLE.
func (d *PostgresDriver) DropUser(ctx context.Context, username string) error {
	pool, err := d.pool(ctx, "postgres")
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "DROP ROLE "+quoteIdent(username))
	return err
}

// pgPrivilegeScope renders the ON-clause target for a GRANT/REVOKE. Table
// privileges (SELECT/INSERT/UPDATE/DELETE/ALL on data) aren't valid on a
// DATABASE object in Postgres — only CONNECT/CREATE/TEMPORARY are — so
// "whole database" (schema == table == "") deliberately targets every table
// in the "public" schema rather than the database object itself, since that
// matches what a user picking "grant SELECT on this database" actually
// means for the common single-schema case. Multi-schema databases need the
// schema/table-scoped calls instead.
func pgPrivilegeScope(database, schema, table string) string {
	switch {
	case table != "":
		if schema == "" {
			schema = "public"
		}
		return "TABLE " + quoteIdent(schema) + "." + quoteIdent(table)
	default:
		if schema == "" {
			schema = "public"
		}
		return "ALL TABLES IN SCHEMA " + quoteIdent(schema)
	}
}

// GrantPrivilege implements UserManager. Runs against database's own pool
// (not the "postgres" maintenance connection) since schema/table grants are
// database-local — connecting to the wrong database would silently grant on
// that database's "public" schema instead of the one the caller asked for.
func (d *PostgresDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "GRANT "+privilege+" ON "+pgPrivilegeScope(database, schema, table)+" TO "+quoteIdent(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *PostgresDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	pool, err := d.pool(ctx, database)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "REVOKE "+privilege+" ON "+pgPrivilegeScope(database, schema, table)+" FROM "+quoteIdent(username))
	return err
}

// ListGrants implements PrivilegeLister: for each database, reports which of
// the common table-data privileges the user holds on ANY table in it — an
// aggregate presence check (via information_schema.role_table_grants), not
// a per-table breakdown, matching the granularity the frontend's "which
// databases does this user have access to" grid actually needs. Schema/
// Table are left "" since this reports at database granularity.
func (d *PostgresDriver) ListGrants(ctx context.Context, username string) ([]GrantInfo, error) {
	databases, err := d.ListDatabases(ctx)
	if err != nil {
		return nil, err
	}
	var out []GrantInfo
	for _, dbName := range databases {
		pool, err := d.pool(ctx, dbName)
		if err != nil {
			continue // e.g. a database this connection can't reach — skip it, not fatal for the others
		}
		rows, err := pool.Query(ctx, `
			SELECT DISTINCT privilege_type FROM information_schema.role_table_grants
			WHERE grantee = $1`, username)
		if err != nil {
			continue
		}
		for rows.Next() {
			var priv string
			if err := rows.Scan(&priv); err == nil {
				out = append(out, GrantInfo{Database: dbName, Privilege: priv})
			}
		}
		rows.Close()
	}
	return out, nil
}

// formatUUID renders pgx's raw 16-byte uuid representation as the standard
// 8-4-4-4-12 hyphenated hex string.
func formatUUID(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (d *PostgresDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.pools {
		p.Close()
	}
	return nil
}
