package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strings"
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

// sqlServerQuote quotes an identifier SQL Server bracket-style, since the
// shared quoteIdent/backtickIdent helpers only cover double-quote and
// backtick dialects.
func sqlServerQuote(s string) string {
	return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
}

func (d *SQLServerDriver) CreateDatabase(ctx context.Context, name string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE DATABASE "+sqlServerQuote(name))
	return err
}

func (d *SQLServerDriver) DropDatabase(ctx context.Context, name string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	d.mu.Lock()
	if conn, ok := d.dbs[name]; ok {
		conn.Close()
		delete(d.dbs, name)
	}
	d.mu.Unlock()
	_, err = db.ExecContext(ctx, "DROP DATABASE "+sqlServerQuote(name))
	return err
}

func (d *SQLServerDriver) CreateSchema(ctx context.Context, database, schema string) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+sqlServerQuote(schema))
	return err
}

// DropSchema lets SQL Server's own error surface when the schema isn't
// empty — SQL Server has no CASCADE for schemas, so we don't add
// destructive workaround logic to force it through.
func (d *SQLServerDriver) DropSchema(ctx context.Context, database, schema string) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP SCHEMA "+sqlServerQuote(schema))
	return err
}

func (d *SQLServerDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return err
	}
	stmt, err := buildCreateTableSQL(sqlServerQuote(schema)+"."+sqlServerQuote(table), columns, sqlServerQuote)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, stmt)
	return err
}

func (d *SQLServerDriver) DropTable(ctx context.Context, database, schema, table string) error {
	if schema == "" {
		schema = "dbo"
	}
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP TABLE "+sqlServerQuote(schema)+"."+sqlServerQuote(table))
	return err
}

func (d *SQLServerDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	if schema == "" {
		schema = "dbo"
	}
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := sqlServerQuote(schema) + "." + sqlServerQuote(table)
	createStmt, err := buildCreateTableSQL(ref, colDefs, sqlServerQuote)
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
		colNames[i] = sqlServerQuote(c.Name)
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

func (d *SQLServerDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: true, DropSchema: true,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer. SQL Server's real plan capture
// (SET SHOWPLAN_XML ON) must run in the SAME session as the statement and
// must NOT actually execute it — this needs a single reserved *sql.Conn
// rather than the pool-style ad hoc connections Query() uses, so it's
// implemented directly against one connection pulled from the database's
// pool and returned immediately after.
func (d *SQLServerDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	db, err := d.db(database)
	if err != nil {
		return QueryResult{}, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer conn.Close()

	// analyze (SET STATISTICS XML ON, which runs the query for real and
	// reports actual row counts/timings) uses the exact same single-
	// connection sequencing as the static plan below — just a different
	// SET pragma — so both variants are handled here.
	setStmt := "SET SHOWPLAN_XML ON"
	if analyze {
		setStmt = "SET STATISTICS XML ON"
	}
	if _, err := conn.ExecContext(ctx, setStmt); err != nil {
		return QueryResult{}, err
	}
	defer conn.ExecContext(ctx, strings.Replace(setStmt, "ON", "OFF", 1))

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}
	var res QueryResult
	res.Columns = cols
	raw := make([]sql.RawBytes, len(cols))
	dest := make([]interface{}, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			break
		}
		row := make([]string, len(cols))
		for i, v := range raw {
			row[i] = string(v)
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, err
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

// Stats implements StatsProvider via sys.dm_exec_sessions/sys.databases/
// sys.master_files.
func (d *SQLServerDriver) Stats(ctx context.Context) (EngineStats, error) {
	db, err := d.db("")
	if err != nil {
		return EngineStats{}, err
	}
	var activeSessions, totalDBs int64
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE is_user_process = 1").Scan(&activeSessions)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sys.databases").Scan(&totalDBs)

	var totalSizeMB float64
	_ = db.QueryRowContext(ctx, "SELECT SUM(size) * 8.0 / 1024 FROM sys.master_files").Scan(&totalSizeMB)

	return EngineStats{Metrics: []StatMetric{
		{Label: "Sesiones de usuario activas", Value: float64(activeSessions), Unit: "count"},
		{Label: "Bases de datos", Value: float64(totalDBs), Unit: "count"},
		{Label: "Tamaño total de archivos", Value: totalSizeMB, Unit: "MB"},
	}}, nil
}

// ListSessions implements SessionManager via sys.dm_exec_sessions joined to
// sys.dm_exec_requests (running query) and sys.dm_exec_sql_text (query text).
func (d *SQLServerDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT s.session_id, COALESCE(s.login_name,''), COALESCE(s.host_name,''),
		       COALESCE(DB_NAME(s.database_id),''), COALESCE(s.status,''),
		       COALESCE(t.text,''), COALESCE(r.total_elapsed_time, 0)
		FROM sys.dm_exec_sessions s
		LEFT JOIN sys.dm_exec_requests r ON r.session_id = s.session_id
		OUTER APPLY sys.dm_exec_sql_text(r.sql_handle) t
		WHERE s.is_user_process = 1
		ORDER BY s.session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionInfo
	for rows.Next() {
		var s SessionInfo
		var sessionID int64
		if err := rows.Scan(&sessionID, &s.User, &s.Client, &s.Database, &s.State, &s.Query, &s.DurationMs); err != nil {
			return nil, err
		}
		s.ID = fmt.Sprintf("%d", sessionID)
		out = append(out, s)
	}
	return out, rows.Err()
}

// KillSession implements SessionManager via KILL <session_id>.
func (d *SQLServerDriver) KillSession(ctx context.Context, id string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "KILL "+id)
	return err
}

// ListUsers implements UserManager via sys.server_principals/sys.sql_logins.
func (d *SQLServerDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT sp.name, CASE WHEN IS_SRVROLEMEMBER('sysadmin', sp.name) = 1 THEN 1 ELSE 0 END
		FROM sys.server_principals sp
		JOIN sys.sql_logins sl ON sl.principal_id = sp.principal_id
		ORDER BY sp.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserInfo
	for rows.Next() {
		var u UserInfo
		var superuser int
		if err := rows.Scan(&u.Name, &superuser); err != nil {
			return nil, err
		}
		u.Superuser = superuser == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUser implements UserManager via CREATE LOGIN ... WITH PASSWORD.
func (d *SQLServerDriver) CreateUser(ctx context.Context, username, password string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE LOGIN "+sqlServerQuote(username)+" WITH PASSWORD = "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager via DROP LOGIN.
func (d *SQLServerDriver) DropUser(ctx context.Context, username string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP LOGIN "+sqlServerQuote(username))
	return err
}

// sqlServerPrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func sqlServerPrivilegeScope(database, schema, table string) string {
	switch {
	case table != "":
		if schema == "" {
			schema = "dbo"
		}
		return "ON OBJECT::" + sqlServerQuote(schema) + "." + sqlServerQuote(table) + " "
	case schema != "":
		return "ON SCHEMA::" + sqlServerQuote(schema) + " "
	default:
		return ""
	}
}

// GrantPrivilege implements UserManager. Table/schema-scoped grants target
// the object/schema; a database-only scope grants a database-level
// permission with no ON clause.
func (d *SQLServerDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "GRANT "+privilege+" "+sqlServerPrivilegeScope(database, schema, table)+"TO "+sqlServerQuote(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *SQLServerDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "REVOKE "+privilege+" "+sqlServerPrivilegeScope(database, schema, table)+"FROM "+sqlServerQuote(username))
	return err
}

func (d *SQLServerDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, db := range d.dbs {
		db.Close()
	}
	return nil
}
