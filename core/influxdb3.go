package dbexplorer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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

// CreateDatabase creates a database via the InfluxDB3 configure API.
func (d *InfluxDB3Driver) CreateDatabase(ctx context.Context, name string) error {
	_, err := d.doJSON(ctx, http.MethodPost, "/api/v3/configure/database", map[string]string{"db": name})
	return err
}

// DropDatabase deletes a database via the InfluxDB3 configure API.
func (d *InfluxDB3Driver) DropDatabase(ctx context.Context, name string) error {
	_, err := d.doJSON(ctx, http.MethodDelete, "/api/v3/configure/database?db="+url.QueryEscape(name), nil)
	return err
}

// CreateSchema/DropSchema: schema is fixed to "iox" for this engine.
func (d *InfluxDB3Driver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *InfluxDB3Driver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

// CreateTable/DropTable: like InfluxDB2, InfluxDB3 tables (measurements) have
// no DDL — they're created implicitly on first write via the line-protocol
// ingest API, not through SQL.
func (d *InfluxDB3Driver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	return ErrUnsupported
}

func (d *InfluxDB3Driver) DropTable(ctx context.Context, database, schema, table string) error {
	return ErrUnsupported
}

// BackupTable: unlike InfluxDB2, InfluxDB3 does speak real SQL over HTTP
// (DataFusion), so SELECT * + rendering INSERT statements the way postgres.go
// does would parse fine — but InfluxDB3 has no SQL INSERT/write endpoint at
// all (writes only happen via the separate /api/v2/write line-protocol
// ingest API), so a script of "INSERT INTO ... VALUES ..." replayed through
// Query would fail on every statement. Rather than produce a backup Restore
// can't actually replay, report this engine as non-backupable.
func (d *InfluxDB3Driver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	return "", ErrUnsupported
}

func (d *InfluxDB3Driver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: false, DropTable: false,
		Backup: false, Restore: false,
	}
}

// Explain implements Explainer. InfluxDB3's SQL layer (Apache DataFusion)
// supports real EXPLAIN/EXPLAIN ANALYZE, so this reuses the exact same
// SQL-over-HTTP path as Query — no separate plan-format handling needed.
func (d *InfluxDB3Driver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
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

// doText issues a request and returns the raw response body instead of
// parsing it as a JSON array of rows — /health and /metrics don't share the
// query/configure endpoints' {db, q} row shape doJSON expects.
func (d *InfluxDB3Driver) doText(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+path, nil)
	if err != nil {
		return "", err
	}
	if d.token != "" {
		req.Header.Set("Authorization", "Bearer "+d.token)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("influxdb3: %s: %s", resp.Status, string(data))
	}
	return string(data), nil
}

// prometheusMetricValue does a minimal scan of Prometheus-format exposition
// text for a single sample of the given metric name (first match, no label
// matching) — enough to pull a couple of numeric gauges out of /metrics
// without pulling in a full Prometheus parsing library for it.
func prometheusMetricValue(text, metric string) (float64, bool) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, metric) {
			continue
		}
		rest := strings.TrimPrefix(line, metric)
		if rest != "" && rest[0] != ' ' && rest[0] != '{' {
			continue // matched a longer metric name sharing this prefix
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if v, err := strconv.ParseFloat(fields[len(fields)-1], 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

// Stats implements StatsProvider. /health reports basic server liveness;
// /metrics (Prometheus exposition format, exposed by both InfluxDB3 Core and
// Enterprise) is scanned for a couple of standard Go-runtime gauges to give
// a sense of process uptime/memory without needing a real admin API.
func (d *InfluxDB3Driver) Stats(ctx context.Context) (EngineStats, error) {
	var metrics []StatMetric

	if body, err := d.doText(ctx, "/health"); err == nil {
		var health map[string]any
		if json.Unmarshal([]byte(body), &health) == nil {
			healthy := 0.0
			if s, _ := health["status"].(string); s == "pass" || s == "ok" || s == "healthy" {
				healthy = 1.0
			}
			metrics = append(metrics, StatMetric{Label: "Servidor saludable", Value: healthy, Unit: "bool"})
		}
	}

	if body, err := d.doText(ctx, "/metrics"); err == nil {
		if start, ok := prometheusMetricValue(body, "process_start_time_seconds"); ok {
			metrics = append(metrics, StatMetric{
				Label: "Tiempo activo (uptime)",
				Value: time.Since(time.Unix(int64(start), 0)).Seconds(),
				Unit:  "s",
			})
		}
		if mem, ok := prometheusMetricValue(body, "process_resident_memory_bytes"); ok {
			metrics = append(metrics, StatMetric{Label: "Memoria residente", Value: mem / (1024 * 1024), Unit: "MB"})
		}
	}

	if len(metrics) == 0 {
		return EngineStats{}, fmt.Errorf("influxdb3: /health y /metrics no respondieron")
	}
	return EngineStats{Metrics: metrics}, nil
}

// SessionManager/UserManager are intentionally NOT implemented: InfluxDB3
// OSS (Core and Enterprise builds) authenticates with a single admin API
// token rather than a multi-user/session model — there's no per-session
// process list or user-account API here comparable to Postgres's
// pg_stat_activity/pg_roles for this adapter to surface.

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
