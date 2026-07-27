package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	go_ora "github.com/sijms/go-ora/v2"
)

func init() {
	RegisterDriver("oracle", newOracleDriver)
}

// OracleDriver implements Driver for Oracle Database.
//
// Oracle has no "list of databases" concept the way Postgres/MySQL do — one
// connection is always scoped to a single service (ConnParams.Database).
// What other engines call a "schema" maps to an Oracle user/owner, so
// ListSchemas here returns real Oracle schemas (all_users) rather than a
// single fixed value — same "collapse when there's only one" sidebar rule
// as SQL Server applies naturally.
//
// Note: go-ora has no public custom-dialer hook (unlike pgx/go-mssqldb/
// go-redis), so SSH-tunneled connections aren't supported for Oracle yet —
// only ConnectDirect. Connect (tunneled) will fail at dial time if attempted.
type OracleDriver struct {
	db *sql.DB
}

func newOracleDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	urlOptions := map[string]string{}
	dsn := go_ora.BuildUrl(params.Host, params.Port, params.Database, params.User, params.Password, urlOptions)
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &OracleDriver{db: db}, nil
}

func (d *OracleDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT ora_database_name FROM dual"))
}

func (d *OracleDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return firstColumn(d.Query(ctx, database,
		`SELECT username FROM all_users ORDER BY username`))
}

func (d *OracleDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT table_name FROM all_tables WHERE owner = :1 ORDER BY table_name`, schema)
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

func (d *OracleDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT c.column_name, c.data_type,
		       CASE WHEN c.nullable='Y' THEN 1 ELSE 0 END,
		       COALESCE(c.data_default,''),
		       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM all_tab_columns c
		LEFT JOIN (
		    SELECT acc.column_name
		    FROM all_constraints ac
		    JOIN all_cons_columns acc ON acc.constraint_name = ac.constraint_name AND acc.owner = ac.owner
		    WHERE ac.constraint_type = 'P' AND ac.owner = :1 AND ac.table_name = :2
		) pk ON pk.column_name = c.column_name
		WHERE c.owner = :1 AND c.table_name = :2
		ORDER BY c.column_id`, schema, table)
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

func (d *OracleDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT i.index_name, c.column_name, CASE WHEN i.uniqueness='UNIQUE' THEN 1 ELSE 0 END
		FROM all_indexes i
		JOIN all_ind_columns c ON c.index_name = i.index_name AND c.index_owner = i.owner
		WHERE i.owner = :1 AND i.table_name = :2
		ORDER BY i.index_name, c.column_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIndexes(rows)
}

func (d *OracleDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT ac.constraint_name, acc.column_name, r_acc.table_name, r_acc.column_name
		FROM all_constraints ac
		JOIN all_cons_columns acc ON acc.constraint_name = ac.constraint_name AND acc.owner = ac.owner
		JOIN all_constraints r_ac ON r_ac.constraint_name = ac.r_constraint_name AND r_ac.owner = ac.r_owner
		JOIN all_cons_columns r_acc ON r_acc.constraint_name = r_ac.constraint_name AND r_acc.owner = r_ac.owner
		WHERE ac.constraint_type = 'R' AND ac.owner = :1 AND ac.table_name = :2`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *OracleDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

// CreateDatabase/DropDatabase are unsupported: a connection is always
// scoped to a single fixed service/database (ConnParams.Database, see
// ListDatabases above) — there's no server-level database to create/drop.
func (d *OracleDriver) CreateDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

func (d *OracleDriver) DropDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

// CreateSchema/DropSchema are unsupported: an Oracle "schema" is really a
// user/login (CREATE USER "name" IDENTIFIED BY <password>), and this API has
// no natural source for a password to assign that user. Rather than invent
// or derive one, we surface this as unsupported instead of doing something
// surprising with credentials.
func (d *OracleDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *OracleDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *OracleDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCreateTableSQL(quoteIdent(schema)+"."+quoteIdent(table), columns, quoteIdent)
	if err != nil {
		return err
	}
	_, err = d.db.ExecContext(ctx, stmt)
	return err
}

func (d *OracleDriver) DropTable(ctx context.Context, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "DROP TABLE "+quoteIdent(schema)+"."+quoteIdent(table))
	return err
}

func (d *OracleDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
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

func (d *OracleDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: false, DropDatabase: false,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer via EXPLAIN PLAN FOR + DBMS_XPLAN.DISPLAY.
// The closer analog for analyze (actually running the query and reporting
// real timings via DBMS_XPLAN.DISPLAY_CURSOR) needs a session-pinned
// two-step SQL_ID lookup that doesn't map cleanly onto this driver's ad hoc
// *sql.DB access — analyze is ignored and the static plan is always
// returned instead.
func (d *OracleDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	if _, err := d.db.ExecContext(ctx, "EXPLAIN PLAN FOR "+query); err != nil {
		return QueryResult{}, err
	}
	result := d.Query(ctx, database, "SELECT * FROM TABLE(DBMS_XPLAN.DISPLAY())")
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// Stats implements StatsProvider with a couple of minimal, broadly-available
// metrics — v$session for connection count and a tablespace usage total.
func (d *OracleDriver) Stats(ctx context.Context) (EngineStats, error) {
	var sessionCount int64
	_ = d.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM v$session WHERE type = 'USER'").Scan(&sessionCount)

	var usedMB float64
	_ = d.db.QueryRowContext(ctx, "SELECT SUM(bytes)/1024/1024 FROM dba_data_files").Scan(&usedMB)

	return EngineStats{Metrics: []StatMetric{
		{Label: "Sesiones de usuario", Value: float64(sessionCount), Unit: "count"},
		{Label: "Tamaño de datafiles", Value: usedMB, Unit: "MB"},
	}}, nil
}

// ListSessions implements SessionManager via v$session joined to v$sql for
// the currently executing statement's text.
func (d *OracleDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT s.sid || ',' || s.serial#, COALESCE(s.username,''), COALESCE(s.machine,''),
		       COALESCE(s.schemaname,''), COALESCE(s.status,''), COALESCE(q.sql_text,''),
		       COALESCE(s.last_call_et, 0) * 1000
		FROM v$session s
		LEFT JOIN v$sql q ON q.sql_id = s.sql_id
		WHERE s.type = 'USER'
		ORDER BY s.sid`)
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

// KillSession implements SessionManager via ALTER SYSTEM KILL SESSION. id is
// expected in Oracle's own "sid,serial#" form, exactly as returned by
// ListSessions above.
func (d *OracleDriver) KillSession(ctx context.Context, id string) error {
	_, err := d.db.ExecContext(ctx, "ALTER SYSTEM KILL SESSION '"+strings.ReplaceAll(id, "'", "''")+"'")
	return err
}

// ListUsers implements UserManager via dba_users.
func (d *OracleDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT username, CASE WHEN username IN ('SYS','SYSTEM') THEN 1 ELSE 0 END
		FROM dba_users ORDER BY username`)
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

// CreateUser implements UserManager via CREATE USER ... IDENTIFIED BY. This
// is distinct from the CreateSchema ErrUnsupported case above: Oracle
// "schemas" there had no password source to draw from, while this
// interface's CreateUser takes one explicitly, so it's a legitimate fit here.
func (d *OracleDriver) CreateUser(ctx context.Context, username, password string) error {
	// Oracle passwords following IDENTIFIED BY aren't standard string
	// literals; a double-quoted identifier is the case-sensitive quoted form
	// Oracle accepts here, and quoteIdent already escapes embedded quotes.
	_, err := d.db.ExecContext(ctx, "CREATE USER "+quoteIdent(username)+" IDENTIFIED BY "+quoteIdent(password))
	return err
}

// DropUser implements UserManager via DROP USER ... CASCADE.
func (d *OracleDriver) DropUser(ctx context.Context, username string) error {
	_, err := d.db.ExecContext(ctx, "DROP USER "+quoteIdent(username)+" CASCADE")
	return err
}

// oraclePrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func oraclePrivilegeScope(schema, table string) string {
	if table != "" && schema != "" {
		return "ON " + quoteIdent(schema) + "." + quoteIdent(table) + " "
	}
	return ""
}

// GrantPrivilege implements UserManager (database is ignored — a connection
// is always scoped to one fixed service, see ListDatabases above).
func (d *OracleDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "GRANT "+privilege+" "+oraclePrivilegeScope(schema, table)+"TO "+quoteIdent(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *OracleDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "REVOKE "+privilege+" "+oraclePrivilegeScope(schema, table)+"FROM "+quoteIdent(username))
	return err
}

func (d *OracleDriver) Close() error {
	return d.db.Close()
}
