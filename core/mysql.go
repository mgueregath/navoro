package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"regexp"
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

func (d *MySQLDriver) CreateDatabase(ctx context.Context, name string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE DATABASE "+backtickIdent(name))
	return err
}

func (d *MySQLDriver) DropDatabase(ctx context.Context, name string) error {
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
	_, err = db.ExecContext(ctx, "DROP DATABASE "+backtickIdent(name))
	return err
}

// CreateSchema/DropSchema are unsupported: MySQL has no schema level
// separate from the database (see ListSchemas above).
func (d *MySQLDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *MySQLDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *MySQLDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	stmt, err := buildCreateTableSQL(backtickIdent(table), columns, backtickIdent)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, stmt)
	return err
}

func (d *MySQLDriver) DropTable(ctx context.Context, database, schema, table string) error {
	db, err := d.db(database)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP TABLE "+backtickIdent(table))
	return err
}

func (d *MySQLDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PRI", Default: c.Default}
	}
	ref := backtickIdent(table)
	createStmt, err := buildCreateTableSQL(ref, colDefs, backtickIdent)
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

func (d *MySQLDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer. MySQL 8.0.18+ supports EXPLAIN ANALYZE
// natively; older versions ignore analyze and get a plain EXPLAIN (MySQL
// itself would error on EXPLAIN ANALYZE if unsupported, which surfaces to
// the caller as a normal query error).
func (d *MySQLDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	prefix := "EXPLAIN "
	if analyze {
		prefix = "EXPLAIN ANALYZE "
	}
	result := d.Query(ctx, database, prefix+query)
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// Stats implements StatsProvider via SHOW GLOBAL STATUS.
func (d *MySQLDriver) Stats(ctx context.Context) (EngineStats, error) {
	db, err := d.db("")
	if err != nil {
		return EngineStats{}, err
	}
	status := map[string]float64{}
	rows, err := db.QueryContext(ctx, "SHOW GLOBAL STATUS")
	if err != nil {
		return EngineStats{}, err
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil {
			var f float64
			fmt.Sscanf(v, "%f", &f)
			status[k] = f
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return EngineStats{}, err
	}

	hitRatio := 0.0
	if reqs := status["Innodb_buffer_pool_read_requests"]; reqs > 0 {
		hitRatio = (1 - status["Innodb_buffer_pool_reads"]/reqs) * 100
	}

	return EngineStats{Metrics: []StatMetric{
		{Label: "Threads conectados", Value: status["Threads_connected"], Unit: "count"},
		{Label: "Threads corriendo", Value: status["Threads_running"], Unit: "count"},
		{Label: "Queries totales", Value: status["Questions"], Unit: "count"},
		{Label: "Uptime", Value: status["Uptime"], Unit: "s"},
		{Label: "InnoDB buffer pool hit ratio", Value: hitRatio, Unit: "%"},
		{Label: "Conexiones abortadas", Value: status["Aborted_connects"], Unit: "count"},
		{Label: "Slow queries", Value: status["Slow_queries"], Unit: "count"},
	}}, nil
}

// ListSessions implements SessionManager via SHOW PROCESSLIST.
func (d *MySQLDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SHOW PROCESSLIST")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []SessionInfo
	raw := make([]sql.RawBytes, len(cols))
	dest := make([]interface{}, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}
	// Column order per MySQL's SHOW PROCESSLIST: Id, User, Host, db, Command, Time, State, Info.
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		get := func(name string) string {
			for i, c := range cols {
				if strings.EqualFold(c, name) {
					return string(raw[i])
				}
			}
			return ""
		}
		var durationMs int64
		fmt.Sscanf(get("Time"), "%d", &durationMs)
		out = append(out, SessionInfo{
			ID: get("Id"), User: get("User"), Client: get("Host"), Database: get("db"),
			State: get("Command"), Query: get("Info"), DurationMs: durationMs * 1000,
		})
	}
	return out, rows.Err()
}

// KillSession implements SessionManager via KILL.
func (d *MySQLDriver) KillSession(ctx context.Context, id string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "KILL "+id)
	return err
}

// ListUsers implements UserManager via mysql.user.
func (d *MySQLDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT User, Host, Super_priv FROM mysql.user ORDER BY User")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserInfo
	for rows.Next() {
		var name, host, superPriv string
		if err := rows.Scan(&name, &host, &superPriv); err != nil {
			return nil, err
		}
		out = append(out, UserInfo{Name: name + "@" + host, Superuser: superPriv == "Y"})
	}
	return out, rows.Err()
}

// CreateUser implements UserManager. username may be "user" or "user@host";
// bare names default to "user@%" (any host), MySQL's usual convention.
func (d *MySQLDriver) CreateUser(ctx context.Context, username, password string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "CREATE USER "+mysqlUserRef(username)+" IDENTIFIED BY "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager.
func (d *MySQLDriver) DropUser(ctx context.Context, username string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP USER "+mysqlUserRef(username))
	return err
}

// mysqlUserRef renders "user"/"user@host" as MySQL's quoted 'user'@'host' account spec.
func mysqlUserRef(username string) string {
	user, host := username, "%"
	if at := strings.LastIndex(username, "@"); at >= 0 {
		user, host = username[:at], username[at+1:]
	}
	return sqlStringLiteral(user) + "@" + sqlStringLiteral(host)
}

// mysqlPrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func mysqlPrivilegeScope(database, table string) string {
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

// GrantPrivilege implements UserManager (schema is ignored — MySQL's schema
// IS the database, see ListSchemas above).
func (d *MySQLDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "GRANT "+privilege+" ON "+mysqlPrivilegeScope(database, table)+" TO "+mysqlUserRef(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *MySQLDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	db, err := d.db("")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "REVOKE "+privilege+" ON "+mysqlPrivilegeScope(database, table)+" FROM "+mysqlUserRef(username))
	return err
}

// mysqlGrantLineRe parses one line of `SHOW GRANTS FOR user` output, e.g.
// "GRANT SELECT, INSERT ON `mydb`.* TO `user`@`%`" — capturing the
// privilege list and the database name (backtick-quoted or `*`).
var mysqlGrantLineRe = regexp.MustCompile("(?i)^GRANT\\s+(.+?)\\s+ON\\s+`?([^`.]+)`?\\.\\S+\\s+TO")

// ListGrants implements PrivilegeLister by parsing SHOW GRANTS FOR — MySQL's
// privilege model is naturally per-database (unlike Postgres', which is
// per-table), so this maps directly onto the frontend's per-database grid
// without needing the aggregate-presence approximation postgres.go uses.
// Global grants (ON *.*) aren't tied to one database and are skipped —
// superusers hit this path but the frontend disables editing for them
// entirely, so it isn't a meaningful gap in practice.
func (d *MySQLDriver) ListGrants(ctx context.Context, username string) ([]GrantInfo, error) {
	db, err := d.db("")
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SHOW GRANTS FOR "+mysqlUserRef(username))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GrantInfo
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			continue
		}
		m := mysqlGrantLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		privileges, dbName := m[1], m[2]
		if dbName == "*" {
			continue
		}
		for _, p := range strings.Split(privileges, ",") {
			p = strings.ToUpper(strings.TrimSpace(p))
			if p == "USAGE" {
				continue
			}
			if p == "ALL PRIVILEGES" {
				p = "ALL"
			}
			out = append(out, GrantInfo{Database: dbName, Privilege: p})
		}
	}
	return out, rows.Err()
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
