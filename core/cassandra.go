package dbexplorer

import (
	"context"
	"net"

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

func (d *CassandraDriver) Close() error {
	d.session.Close()
	return nil
}
