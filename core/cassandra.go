package dbexplorer

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/gocql/gocql"
)

func init() {
	RegisterDriver("cassandra", newCassandraDriver)
}

// gocqlDialer adapts a DialFunc to gocql.Dialer.
type gocqlDialer struct{ dial DialFunc }

func (d gocqlDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d.dial(network, addr)
}

// CassandraDriver implements Driver for Cassandra/ScyllaDB. Keyspaces are
// Cassandra's "databases"; there's no separate schema level (a keyspace
// already contains tables directly), so ListSchemas returns a single value
// and the sidebar collapses it, same as MySQL. Cassandra has no foreign key
// constraints, so GetForeignKeys always returns an empty slice.
type CassandraDriver struct {
	session *gocql.Session
}

func newCassandraDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 9042
	}
	cluster := gocql.NewCluster(host)
	cluster.Port = port
	if params.User != "" {
		cluster.Authenticator = gocql.PasswordAuthenticator{Username: params.User, Password: params.Password}
	}
	if params.Dial != nil {
		cluster.Dialer = gocqlDialer{dial: params.Dial}
	}
	session, err := cluster.CreateSession()
	if err != nil {
		return nil, err
	}
	return &CassandraDriver{session: session}, nil
}

func (d *CassandraDriver) ListDatabases(ctx context.Context) ([]string, error) {
	iter := d.session.Query(`SELECT keyspace_name FROM system_schema.keyspaces`).WithContext(ctx).Iter()
	var out []string
	var ks string
	for iter.Scan(&ks) {
		if ks != "system" && ks != "system_schema" && ks != "system_auth" && ks != "system_distributed" && ks != "system_traces" {
			out = append(out, ks)
		}
	}
	return out, iter.Close()
}

func (d *CassandraDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{database}, nil
}

func (d *CassandraDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	iter := d.session.Query(`SELECT table_name FROM system_schema.tables WHERE keyspace_name = ?`, database).WithContext(ctx).Iter()
	var out []string
	var t string
	for iter.Scan(&t) {
		out = append(out, t)
	}
	return out, iter.Close()
}

func (d *CassandraDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	iter := d.session.Query(
		`SELECT column_name, type, kind FROM system_schema.columns WHERE keyspace_name = ? AND table_name = ?`,
		database, table).WithContext(ctx).Iter()
	var cols []QueryColumn
	var name, typ, kind string
	for iter.Scan(&name, &typ, &kind) {
		key := ""
		if kind == "partition_key" || kind == "clustering" {
			key = "PK"
		}
		cols = append(cols, QueryColumn{Name: name, DataType: typ, Nullable: key == "", Key: key})
	}
	return cols, iter.Close()
}

func (d *CassandraDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	iter := d.session.Query(
		`SELECT index_name, options FROM system_schema.indexes WHERE keyspace_name = ? AND table_name = ?`,
		database, table).WithContext(ctx).Iter()
	var out []Index
	var name string
	var options map[string]string
	for iter.Scan(&name, &options) {
		out = append(out, Index{Name: name, Columns: []string{options["target"]}})
	}
	return out, iter.Close()
}

func (d *CassandraDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	// Cassandra has no foreign key constraints.
	return nil, nil
}

func (d *CassandraDriver) Query(ctx context.Context, database, query string) QueryResult {
	iter := d.session.Query(query).WithContext(ctx).Iter()
	cols := iter.Columns()
	colNames := make([]string, len(cols))
	for i, c := range cols {
		colNames[i] = c.Name
	}
	res := QueryResult{Columns: colNames}
	for {
		row := make(map[string]interface{})
		if !iter.MapScan(row) {
			break
		}
		strRow := make([]string, len(colNames))
		for i, name := range colNames {
			if v, ok := row[name]; ok && v != nil {
				strRow[i] = toString(v)
			}
		}
		res.Rows = append(res.Rows, strRow)
	}
	if err := iter.Close(); err != nil {
		res.Error = err.Error()
	}
	res.RowCount = len(res.Rows)
	return res
}

// buildCassandraCreateTableCQL renders a CQL CREATE TABLE statement.
// Unlike the shared buildCreateTableSQL helper, CQL columns don't support
// NOT NULL or DEFAULT clauses at all, so this can't reuse it — it only
// emits "name type" per column plus a trailing PRIMARY KEY (...) clause,
// which is valid CQL column-definition syntax (same shape as the SQL
// dialects: a comma-separated trailing item inside the same parens).
func buildCassandraCreateTableCQL(tableRef string, columns []ColumnDef) (string, error) {
	if len(columns) == 0 {
		return "", fmt.Errorf("la tabla debe tener al menos una columna")
	}
	var defs []string
	var pk []string
	for _, c := range columns {
		if c.Name == "" || c.Type == "" {
			return "", fmt.Errorf("cada columna requiere nombre y tipo")
		}
		defs = append(defs, quoteIdent(c.Name)+" "+c.Type)
		if c.PrimaryKey {
			pk = append(pk, quoteIdent(c.Name))
		}
	}
	if len(pk) == 0 {
		return "", fmt.Errorf("la tabla debe tener al menos una columna de llave primaria")
	}
	defs = append(defs, "PRIMARY KEY ("+strings.Join(pk, ", ")+")")
	return fmt.Sprintf("CREATE TABLE %s (\n  %s\n)", tableRef, strings.Join(defs, ",\n  ")), nil
}

// CreateDatabase creates a keyspace. SimpleStrategy with replication_factor
// 1 is a reasonable single-node/dev default — it is NOT meant for
// production multi-datacenter clusters, which should use NetworkTopologyStrategy
// with per-DC replication factors instead.
func (d *CassandraDriver) CreateDatabase(ctx context.Context, name string) error {
	stmt := `CREATE KEYSPACE ` + quoteIdent(name) + ` WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1}`
	return d.session.Query(stmt).WithContext(ctx).Exec()
}

func (d *CassandraDriver) DropDatabase(ctx context.Context, name string) error {
	return d.session.Query(`DROP KEYSPACE ` + quoteIdent(name)).WithContext(ctx).Exec()
}

// CreateSchema/DropSchema are unsupported: a keyspace already is the
// "schema" level here (see ListSchemas above), nothing separate to create.
func (d *CassandraDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *CassandraDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *CassandraDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCassandraCreateTableCQL(quoteIdent(database)+"."+quoteIdent(table), columns)
	if err != nil {
		return err
	}
	return d.session.Query(stmt).WithContext(ctx).Exec()
}

func (d *CassandraDriver) DropTable(ctx context.Context, database, schema, table string) error {
	return d.session.Query(`DROP TABLE ` + quoteIdent(database) + "." + quoteIdent(table)).WithContext(ctx).Exec()
}

func (d *CassandraDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := quoteIdent(database) + "." + quoteIdent(table)
	createStmt, err := buildCassandraCreateTableCQL(ref, colDefs)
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

func (d *CassandraDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// cassandraTraceCapture implements gocql.Tracer to grab the trace session
// ID gocql assigns a traced query, so Explain can look it up afterwards in
// system_traces.
type cassandraTraceCapture struct{ id []byte }

func (t *cassandraTraceCapture) Trace(traceID []byte) { t.id = traceID }

// Explain implements Explainer. CQL has no text EXPLAIN/query-plan facility
// comparable to SQL engines — the closest analog is enabling tracing
// (query.Trace(...)) on the query, actually running it, and reading back
// the recorded steps from system_traces.events. analyze is ignored: tracing
// only ever works against a real execution, there's no "static plan without
// running it" variant to switch to.
func (d *CassandraDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	capture := &cassandraTraceCapture{}
	iter := d.session.Query(query).WithContext(ctx).Trace(capture).Iter()
	if err := iter.Close(); err != nil {
		return QueryResult{}, err
	}
	if capture.id == nil {
		return QueryResult{}, fmt.Errorf("cassandra no devolvió un trace id para esta consulta")
	}

	// Trace events are written asynchronously by the cluster after the
	// query completes; a short wait avoids reading system_traces before
	// the rows land.
	select {
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return QueryResult{}, ctx.Err()
	}

	traceIter := d.session.Query(
		`SELECT activity, source, source_elapsed, thread FROM system_traces.events WHERE session_id = ?`,
		capture.id).WithContext(ctx).Iter()
	res := QueryResult{Columns: []string{"activity", "source", "source_elapsed", "thread"}}
	var activity, source, thread string
	var sourceElapsed int
	for traceIter.Scan(&activity, &source, &sourceElapsed, &thread) {
		res.Rows = append(res.Rows, []string{activity, source, fmt.Sprintf("%d", sourceElapsed), thread})
	}
	if err := traceIter.Close(); err != nil {
		return QueryResult{}, err
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

// Stats implements StatsProvider with minimal cluster-topology metrics —
// cluster-wide resource metrics (heap, throughput, ...) live in JMX, not in
// anything queryable via CQL, so this stays to what system.local/
// system.peers can report.
func (d *CassandraDriver) Stats(ctx context.Context) (EngineStats, error) {
	var peerCount int64
	iter := d.session.Query(`SELECT peer FROM system.peers`).WithContext(ctx).Iter()
	var peer net.IP
	for iter.Scan(&peer) {
		peerCount++
	}
	if err := iter.Close(); err != nil {
		return EngineStats{}, err
	}

	var clusterName string
	_ = d.session.Query(`SELECT cluster_name FROM system.local`).WithContext(ctx).Scan(&clusterName)

	return EngineStats{Metrics: []StatMetric{
		{Label: "Nodos visibles (peers + local)", Value: float64(peerCount) + 1, Unit: "count"},
	}}, nil
}

// SessionManager is deliberately NOT implemented: CQL has no native
// session/process list — that lives in nodetool/JMX, not in anything
// queryable through this driver's CQL Query() path.

// ListUsers implements UserManager via system_auth.roles (Cassandra's own
// user concept when role-based auth is enabled on the cluster).
func (d *CassandraDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	iter := d.session.Query(`SELECT role, is_superuser, member_of FROM system_auth.roles`).WithContext(ctx).Iter()
	var out []UserInfo
	var role string
	var isSuperuser bool
	var memberOf []string
	for iter.Scan(&role, &isSuperuser, &memberOf) {
		out = append(out, UserInfo{Name: role, Superuser: isSuperuser, Roles: memberOf})
	}
	return out, iter.Close()
}

// CreateUser implements UserManager via CREATE ROLE ... WITH PASSWORD AND LOGIN = true.
func (d *CassandraDriver) CreateUser(ctx context.Context, username, password string) error {
	stmt := "CREATE ROLE " + quoteIdent(username) + " WITH PASSWORD = " + sqlStringLiteral(password) + " AND LOGIN = true"
	return d.session.Query(stmt).WithContext(ctx).Exec()
}

// DropUser implements UserManager via DROP ROLE.
func (d *CassandraDriver) DropUser(ctx context.Context, username string) error {
	return d.session.Query(`DROP ROLE ` + quoteIdent(username)).WithContext(ctx).Exec()
}

// cassandraPrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func cassandraPrivilegeScope(database, table string) string {
	switch {
	case table != "" && database != "":
		return "ON TABLE " + quoteIdent(database) + "." + quoteIdent(table)
	case database != "":
		return "ON KEYSPACE " + quoteIdent(database)
	default:
		return "ON ALL KEYSPACES"
	}
}

// GrantPrivilege implements UserManager (schema is ignored — a keyspace
// already is the schema level here, see ListSchemas above).
func (d *CassandraDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	stmt := "GRANT " + privilege + " " + cassandraPrivilegeScope(database, table) + " TO " + quoteIdent(username)
	return d.session.Query(stmt).WithContext(ctx).Exec()
}

// RevokePrivilege implements UserManager.
func (d *CassandraDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	stmt := "REVOKE " + privilege + " " + cassandraPrivilegeScope(database, table) + " FROM " + quoteIdent(username)
	return d.session.Query(stmt).WithContext(ctx).Exec()
}

func (d *CassandraDriver) Close() error {
	d.session.Close()
	return nil
}
