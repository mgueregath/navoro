package dbexplorer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

func init() {
	RegisterDriver("influxdb3", newInfluxDB3Driver)
}

// InfluxDB3Driver implements Driver for InfluxDB 3.x, which (unlike 1.x/
// 2.x) supports real SQL over HTTP (built on Apache DataFusion), so it fits
// the standard relational Driver shape directly — no separate query
// language handling needed. ConnParams.Password carries the API token
// (InfluxDB3 auth is token-based, not user/password); ConnParams.Database,
// if set, is used as the default database.
//
// Note: reached over plain HTTP request/response, so ConnParams.Dial (SSH
// tunneling) is honored via a custom http.Transport dialer.
type InfluxDB3Driver struct {
	client  *http.Client
	baseURL string
	token   string
}

func newInfluxDB3Driver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 8181
	}
	transport := &http.Transport{}
	if params.Dial != nil {
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return params.Dial(network, addr)
		}
	}
	d := &InfluxDB3Driver{
		client:  &http.Client{Transport: transport, Timeout: 30 * time.Second},
		baseURL: fmt.Sprintf("http://%s:%d", host, port),
		token:   params.Password,
	}
	if _, err := d.ListDatabases(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *InfluxDB3Driver) doJSON(ctx context.Context, method, path string, body any) ([]map[string]any, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.baseURL+path, reqBody)
	if err != nil {
		return nil, err
	}
	if d.token != "" {
		req.Header.Set("Authorization", "Bearer "+d.token)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("influxdb3: %s: %s", resp.Status, string(data))
	}
	if len(data) == 0 {
		return nil, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("influxdb3: unexpected response: %w", err)
	}
	return rows, nil
}

func (d *InfluxDB3Driver) querySQL(ctx context.Context, database, sql string) ([]map[string]any, error) {
	return d.doJSON(ctx, http.MethodPost, "/api/v3/query_sql", map[string]string{
		"db": database, "q": sql, "format": "json",
	})
}

func (d *InfluxDB3Driver) ListDatabases(ctx context.Context) ([]string, error) {
	rows, err := d.doJSON(ctx, http.MethodGet, "/api/v3/configure/database", nil)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if name, ok := r["name"].(string); ok {
			out = append(out, name)
		} else if name, ok := r["db"].(string); ok {
			out = append(out, name)
		}
	}
	return out, nil
}

func (d *InfluxDB3Driver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"iox"}, nil
}

func (d *InfluxDB3Driver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.querySQL(ctx, database,
		`SELECT table_name FROM information_schema.tables WHERE table_schema = 'iox' ORDER BY table_name`)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if v, ok := r["table_name"].(string); ok {
			out = append(out, v)
		}
	}
	return out, nil
}

func (d *InfluxDB3Driver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.querySQL(ctx, database, fmt.Sprintf(
		`SELECT column_name, data_type, is_nullable FROM information_schema.columns WHERE table_name = '%s' ORDER BY ordinal_position`,
		sqlEscape(table)))
	if err != nil {
		return nil, err
	}
	var cols []QueryColumn
	for _, r := range rows {
		c := QueryColumn{
			Name:     toString(r["column_name"]),
			DataType: toString(r["data_type"]),
		}
		c.Nullable = toString(r["is_nullable"]) != "NO"
		if c.Name == "time" {
			c.Key = "PK" // InfluxDB's implicit time column
		}
		cols = append(cols, c)
	}
	return cols, nil
}

func (d *InfluxDB3Driver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	// InfluxDB3 has no user-managed secondary indexes.
	return nil, nil
}

func (d *InfluxDB3Driver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	return nil, nil
}

func (d *InfluxDB3Driver) Query(ctx context.Context, database, query string) QueryResult {
	rows, err := d.querySQL(ctx, database, query)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	if len(rows) == 0 {
		return QueryResult{}
	}
	var cols []string
	for k := range rows[0] {
		cols = append(cols, k)
	}
	res := QueryResult{Columns: cols}
	for _, r := range rows {
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = toString(r[c])
		}
		res.Rows = append(res.Rows, row)
	}
	res.RowCount = len(res.Rows)
	return res
}

func (d *InfluxDB3Driver) Close() error {
	d.client.CloseIdleConnections()
	return nil
}

func sqlEscape(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			out = append(out, '\'', '\'')
		} else {
			out = append(out, s[i])
		}
	}
	return string(out)
}
