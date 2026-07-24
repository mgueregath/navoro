package dbexplorer

import (
	"context"
	"fmt"
	"net"
	nethttp "net/http"

	influxdb2 "github.com/influxdata/influxdb-client-go/v2"
)

func init() {
	RegisterDriver("influxdb2", newInfluxDB2Driver)
}

// InfluxDB2Driver implements Driver for InfluxDB 2.x. Unlike InfluxDB 3.x
// (SQL, see influxdb3.go), 2.x only speaks Flux — a functional query
// language, not SQL. Its Query method therefore expects Flux text, not SQL;
// the frontend has no per-engine language switch, it's just a plain text
// editor either way. "Organization" (ConnParams.Database) scopes every
// call; buckets stand in for "databases", and measurements (found via the
// influxdata/influxdb/schema Flux package) stand in for "tables".
type InfluxDB2Driver struct {
	client influxdb2.Client
	org    string
}

func newInfluxDB2Driver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 8086
	}
	opts := influxdb2.DefaultOptions()
	if params.Dial != nil {
		transport := &nethttp.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return params.Dial(network, addr)
			},
		}
		opts.SetHTTPClient(&nethttp.Client{Transport: transport})
	}
	client := influxdb2.NewClientWithOptions(fmt.Sprintf("http://%s:%d", host, port), params.Password, opts)
	if ok, err := client.Ping(ctx); err != nil || !ok {
		client.Close()
		if err == nil {
			err = fmt.Errorf("influxdb2: server not reachable")
		}
		return nil, err
	}
	return &InfluxDB2Driver{client: client, org: params.Database}, nil
}

func (d *InfluxDB2Driver) ListDatabases(ctx context.Context) ([]string, error) {
	buckets, err := d.client.BucketsAPI().FindBucketsByOrgName(ctx, d.org)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range *buckets {
		out = append(out, b.Name)
	}
	return out, nil
}

func (d *InfluxDB2Driver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"default"}, nil
}

func (d *InfluxDB2Driver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	flux := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.measurements(bucket: %q)`, database)
	return d.fluxFirstColumn(ctx, flux, "_value")
}

func (d *InfluxDB2Driver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	fields := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.fieldKeys(bucket: %q, predicate: (r) => r._measurement == %q)`, database, table)
	fieldNames, err := d.fluxFirstColumn(ctx, fields, "_value")
	if err != nil {
		return nil, err
	}
	tags := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.tagKeys(bucket: %q, predicate: (r) => r._measurement == %q)`, database, table)
	tagNames, _ := d.fluxFirstColumn(ctx, tags, "_value")

	cols := []QueryColumn{{Name: "time", DataType: "timestamp", Key: "PK"}}
	for _, t := range tagNames {
		if t == "_measurement" || t == "_field" || t == "_time" || t == "_value" {
			continue
		}
		cols = append(cols, QueryColumn{Name: t, DataType: "tag"})
	}
	for _, f := range fieldNames {
		cols = append(cols, QueryColumn{Name: f, DataType: "field", Nullable: true})
	}
	return cols, nil
}

func (d *InfluxDB2Driver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	// InfluxDB has no user-managed secondary indexes (tags are auto-indexed).
	return nil, nil
}

func (d *InfluxDB2Driver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	return nil, nil
}

func (d *InfluxDB2Driver) fluxFirstColumn(ctx context.Context, flux, field string) ([]string, error) {
	result, err := d.client.QueryAPI(d.org).Query(ctx, flux)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	var out []string
	for result.Next() {
		if v, ok := result.Record().ValueByKey(field).(string); ok {
			out = append(out, v)
		}
	}
	return out, result.Err()
}

func (d *InfluxDB2Driver) Query(ctx context.Context, database, flux string) QueryResult {
	result, err := d.client.QueryAPI(d.org).Query(ctx, flux)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	defer result.Close()

	var cols []string
	seen := map[string]bool{}
	var res QueryResult
	for result.Next() {
		values := result.Record().Values()
		if len(cols) == 0 {
			for k := range values {
				if !seen[k] {
					seen[k] = true
					cols = append(cols, k)
				}
			}
			res.Columns = cols
		}
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = toString(values[c])
		}
		res.Rows = append(res.Rows, row)
	}
	if err := result.Err(); err != nil {
		return QueryResult{Error: err.Error()}
	}
	res.RowCount = len(res.Rows)
	return res
}

func (d *InfluxDB2Driver) Close() error {
	d.client.Close()
	return nil
}
