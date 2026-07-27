package dbexplorer

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

func init() {
	RegisterDriver("neo4j", newNeo4jDriver)
}

// Neo4jDriver implements Driver for Neo4j. It's a graph database, not
// relational — this is a minimal mapping onto the existing tree/query UI
// rather than a real graph browser: node labels stand in for "tables"
// (GetColumns samples nodes to report property keys), and Query runs raw
// Cypher instead of SQL, flattened into the same tabular QueryResult. There
// is no dedicated node/relationship visualization.
//
// Note: the neo4j-go-driver has no public custom-dialer hook, so
// SSH-tunneled connections aren't supported for Neo4j yet — only
// ConnectDirect.
type Neo4jDriver struct {
	driver neo4j.DriverWithContext
}

func newNeo4jDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 7687
	}
	drv, err := neo4j.NewDriverWithContext(
		fmt.Sprintf("bolt://%s:%d", host, port),
		neo4j.BasicAuth(params.User, params.Password, ""))
	if err != nil {
		return nil, err
	}
	if err := drv.VerifyConnectivity(ctx); err != nil {
		drv.Close(ctx)
		return nil, err
	}
	return &Neo4jDriver{driver: drv}, nil
}

func (d *Neo4jDriver) run(ctx context.Context, cypher string, params map[string]any) (*neo4j.EagerResult, error) {
	return neo4j.ExecuteQuery(ctx, d.driver, cypher, params, neo4j.EagerResultTransformer)
}

func (d *Neo4jDriver) ListDatabases(ctx context.Context) ([]string, error) {
	res, err := d.run(ctx, `CALL db.databases() YIELD name RETURN name`, nil)
	if err != nil || len(res.Records) == 0 {
		// Community edition has no multi-database support — fall back to
		// the single default database.
		return []string{"neo4j"}, nil
	}
	var out []string
	for _, r := range res.Records {
		if v, ok := r.Values[0].(string); ok && v != "system" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		out = []string{"neo4j"}
	}
	return out, nil
}

func (d *Neo4jDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"default"}, nil
}

func (d *Neo4jDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	res, err := d.run(ctx, `CALL db.labels() YIELD label RETURN label ORDER BY label`, nil)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range res.Records {
		if v, ok := r.Values[0].(string); ok {
			out = append(out, v)
		}
	}
	return out, nil
}

func (d *Neo4jDriver) GetColumns(ctx context.Context, database, schema, label string) ([]QueryColumn, error) {
	res, err := d.run(ctx,
		fmt.Sprintf("MATCH (n:`%s`) RETURN keys(n) AS k LIMIT 200", cypherEscapeLabel(label)), nil)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var cols []QueryColumn
	for _, r := range res.Records {
		keys, _ := r.Values[0].([]any)
		for _, k := range keys {
			name, ok := k.(string)
			if !ok || seen[name] {
				continue
			}
			seen[name] = true
			cols = append(cols, QueryColumn{Name: name, DataType: "property", Nullable: true})
		}
	}
	return cols, nil
}

func (d *Neo4jDriver) GetIndexes(ctx context.Context, database, schema, label string) ([]Index, error) {
	res, err := d.run(ctx, `SHOW INDEXES YIELD name, labelsOrTypes, properties`, nil)
	if err != nil {
		// SHOW INDEXES requires Neo4j 4.3+ — degrade gracefully on older servers.
		return nil, nil
	}
	var out []Index
	for _, r := range res.Records {
		name, _ := r.Values[0].(string)
		labels, _ := r.Values[1].([]any)
		if len(labels) == 0 {
			continue
		}
		if l, ok := labels[0].(string); !ok || l != label {
			continue
		}
		propsRaw, _ := r.Values[2].([]any)
		var props []string
		for _, p := range propsRaw {
			if s, ok := p.(string); ok {
				props = append(props, s)
			}
		}
		out = append(out, Index{Name: name, Columns: props})
	}
	return out, nil
}

func (d *Neo4jDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	// Relationships are Neo4j's analogue, but they don't map cleanly onto a
	// column-level foreign key — left empty for now.
	return nil, nil
}

func (d *Neo4jDriver) Query(ctx context.Context, database, cypher string) QueryResult {
	res, err := d.run(ctx, cypher, nil)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	result := QueryResult{Columns: res.Keys}
	graph := &GraphData{}
	seenNode := map[string]bool{}
	seenEdge := map[string]bool{}
	for _, r := range res.Records {
		row := make([]string, len(r.Values))
		for i, v := range r.Values {
			row[i] = toString(v)
			collectGraphValue(v, graph, seenNode, seenEdge)
		}
		result.Rows = append(result.Rows, row)
	}
	result.RowCount = len(result.Rows)
	if len(graph.Nodes) > 0 {
		result.Graph = graph
	}
	return result
}

// collectGraphValue walks a Cypher result value looking for
// neo4j.Node/Relationship/Path — directly returned, or nested inside a
// list/map (e.g. RETURN collect(n), RETURN {a: n, b: rel}) — and appends any
// found into graph, deduplicating by element ID.
func collectGraphValue(v any, graph *GraphData, seenNode, seenEdge map[string]bool) {
	switch t := v.(type) {
	case neo4j.Node:
		if !seenNode[t.ElementId] {
			seenNode[t.ElementId] = true
			graph.Nodes = append(graph.Nodes, GraphNode{ID: t.ElementId, Labels: t.Labels, Props: t.Props})
		}
	case neo4j.Relationship:
		if !seenEdge[t.ElementId] {
			seenEdge[t.ElementId] = true
			graph.Edges = append(graph.Edges, GraphEdge{
				ID: t.ElementId, Type: t.Type, From: t.StartElementId, To: t.EndElementId, Props: t.Props,
			})
		}
	case neo4j.Path:
		for _, n := range t.Nodes {
			collectGraphValue(n, graph, seenNode, seenEdge)
		}
		for _, rel := range t.Relationships {
			collectGraphValue(rel, graph, seenNode, seenEdge)
		}
	case []any:
		for _, item := range t {
			collectGraphValue(item, graph, seenNode, seenEdge)
		}
	case map[string]any:
		for _, item := range t {
			collectGraphValue(item, graph, seenNode, seenEdge)
		}
	}
}

// CreateDatabase runs CREATE DATABASE against the "system" database, per
// Neo4j's multi-database administration model. This only works on Enterprise
// edition; Community will return the server's own clear error, which we let
// propagate as-is rather than trying to detect the edition ourselves.
func (d *Neo4jDriver) CreateDatabase(ctx context.Context, name string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, "CREATE DATABASE $name",
		map[string]any{"name": name}, neo4j.EagerResultTransformer,
		neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

// DropDatabase runs DROP DATABASE against the "system" database.
func (d *Neo4jDriver) DropDatabase(ctx context.Context, name string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, "DROP DATABASE $name",
		map[string]any{"name": name}, neo4j.EagerResultTransformer,
		neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

// CreateSchema/DropSchema: schema is fixed to "default" for this engine.
func (d *Neo4jDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *Neo4jDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

// CreateTable/DropTable: a label has no DDL — "creating" one means inserting
// nodes carrying it (there's nothing to create ahead of time), and "dropping"
// one would mean deleting every node with that label, which is a far more
// destructive/ambiguous operation than a table drop and shouldn't be offered
// under that name.
func (d *Neo4jDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	return ErrUnsupported
}

func (d *Neo4jDriver) DropTable(ctx context.Context, database, schema, table string) error {
	return ErrUnsupported
}

// BackupTable renders every node carrying the given label as a `CREATE`
// Cypher statement so Restore (which replays a backup as a script of
// statements) can recreate them. Only recreates nodes, not relationships —
// relationships are already out of scope elsewhere in this driver (see
// GetForeignKeys), and a node-only backup is an honest, well-known
// limitation rather than a silent one.
func (d *Neo4jDriver) BackupTable(ctx context.Context, database, schema, label string) (string, error) {
	res, err := d.run(ctx, fmt.Sprintf("MATCH (n:`%s`) RETURN n", cypherEscapeLabel(label)), nil)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("// Backup of label `%s` — recreates nodes only, relationships are not captured.\n", cypherEscapeLabel(label)))
	for _, r := range res.Records {
		node, ok := r.Values[0].(neo4j.Node)
		if !ok {
			continue
		}
		sb.WriteString(fmt.Sprintf("CREATE (:`%s` %s);\n", cypherEscapeLabel(label), cypherPropsLiteral(node.Props)))
	}
	return sb.String(), nil
}

func (d *Neo4jDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: false, DropTable: false,
		Backup: true, Restore: true,
	}
}

// cypherPropsLiteral renders a node's property map as a Cypher map literal
// (e.g. `{name: 'Ada', age: 42}`) for use inside a CREATE statement.
func cypherPropsLiteral(props map[string]any) string {
	if len(props) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("`%s`: %s", cypherEscapeLabel(k), cypherValueLiteral(props[k])))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// cypherValueLiteral renders a single property value as a Cypher literal.
func cypherValueLiteral(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		escaped := strings.ReplaceAll(t, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, "'", `\'`)
		return "'" + escaped + "'"
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64)
	case []any:
		parts := make([]string, len(t))
		for i, item := range t {
			parts[i] = cypherValueLiteral(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		escaped := strings.ReplaceAll(fmt.Sprintf("%v", t), "'", `\'`)
		return "'" + escaped + "'"
	}
}

// Explain implements Explainer using Cypher's own native EXPLAIN/PROFILE
// query prefixes. EXPLAIN returns the plan without running the query (so
// Records is typically empty — that's a legitimate "no resultset" outcome,
// not an error); PROFILE actually runs it and additionally attaches profiled
// timings/row counts to the ResultSummary, but rendering that plan tree as
// text is left as a nice-to-have for later — the row data PROFILE produces
// (like a normal query) is returned here the same way Query does it.
func (d *Neo4jDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	prefix := "EXPLAIN "
	if analyze {
		prefix = "PROFILE "
	}
	res, err := d.run(ctx, prefix+query, nil)
	if err != nil {
		return QueryResult{}, err
	}
	result := QueryResult{Columns: res.Keys}
	for _, r := range res.Records {
		row := make([]string, len(r.Values))
		for i, v := range r.Values {
			row[i] = toString(v)
		}
		result.Rows = append(result.Rows, row)
	}
	result.RowCount = len(result.Rows)
	return result, nil
}

// Stats implements StatsProvider with a single, edition-agnostic reading:
// the number of currently active transactions via SHOW TRANSACTIONS. The
// richer per-JMX-bean metrics (CALL dbms.queryJmx(...)) are Enterprise-only
// and considerably more involved to map onto a flat StatMetric list, so
// they're skipped in favor of this one reliable number.
func (d *Neo4jDriver) Stats(ctx context.Context) (EngineStats, error) {
	res, err := d.run(ctx, `SHOW TRANSACTIONS YIELD transactionId`, nil)
	if err != nil {
		return EngineStats{}, err
	}
	return EngineStats{Metrics: []StatMetric{
		{Label: "Transacciones activas", Value: float64(len(res.Records)), Unit: "count"},
	}}, nil
}

// ListSessions implements SessionManager via SHOW TRANSACTIONS, which lists
// every in-progress transaction on the server (including its currently
// running query, if any) — Neo4j's closest equivalent to a process list.
// Unlike SHOW USERS/CREATE USER/etc. below, SHOW TRANSACTIONS is NOT
// Enterprise-only: Community edition supports it too (scoped to its single
// default database), so this should work on either edition.
//
// DurationMs is left at zero: SHOW TRANSACTIONS exposes elapsed time as a
// Duration-typed column, not a millisecond scalar, and converting that
// precisely isn't attempted here (SessionInfo's own doc comment allows
// fields that don't cleanly apply to be left at their zero value).
func (d *Neo4jDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	res, err := d.run(ctx,
		`SHOW TRANSACTIONS YIELD transactionId, database, username, clientAddress, currentQuery, status`, nil)
	if err != nil {
		return nil, err
	}
	var out []SessionInfo
	for _, r := range res.Records {
		out = append(out, SessionInfo{
			ID:       toString(r.Values[0]),
			Database: toString(r.Values[1]),
			User:     toString(r.Values[2]),
			Client:   toString(r.Values[3]),
			Query:    toString(r.Values[4]),
			State:    toString(r.Values[5]),
		})
	}
	return out, nil
}

// KillSession implements SessionManager via TERMINATE TRANSACTIONS, which
// (like SHOW TRANSACTIONS) takes a list of transaction ids — passed here as
// a single-element parameter list rather than splicing the id into the
// query text.
func (d *Neo4jDriver) KillSession(ctx context.Context, id string) error {
	_, err := d.run(ctx, `TERMINATE TRANSACTIONS $ids`, map[string]any{"ids": []string{id}})
	return err
}

// ListUsers implements UserManager via SHOW USERS, run against the "system"
// database per Neo4j's administration model — same pattern CreateDatabase
// already uses. Like CreateDatabase, this is Enterprise-only in real Neo4j
// (Community has no role-based access control); on Community this simply
// surfaces the server's own error, which we let propagate as-is rather than
// trying to detect the edition ourselves.
func (d *Neo4jDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	res, err := neo4j.ExecuteQuery(ctx, d.driver, `SHOW USERS YIELD user, roles, suspended`,
		nil, neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("system"))
	if err != nil {
		return nil, err
	}
	var out []UserInfo
	for _, r := range res.Records {
		u := UserInfo{Name: toString(r.Values[0])}
		if roles, ok := r.Values[1].([]any); ok {
			for _, rl := range roles {
				name, ok := rl.(string)
				if !ok {
					continue
				}
				u.Roles = append(u.Roles, name)
				if name == "admin" {
					u.Superuser = true
				}
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// CreateUser implements UserManager via CREATE USER ... SET PASSWORD,
// against the "system" database. Enterprise-only, same caveat as ListUsers.
func (d *Neo4jDriver) CreateUser(ctx context.Context, username, password string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, `CREATE USER $name SET PASSWORD $password CHANGE NOT REQUIRED`,
		map[string]any{"name": username, "password": password},
		neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

// DropUser implements UserManager via DROP USER, against "system".
// Enterprise-only, same caveat as ListUsers.
func (d *Neo4jDriver) DropUser(ctx context.Context, username string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, `DROP USER $name`,
		map[string]any{"name": username},
		neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

// GrantPrivilege implements UserManager as GRANT ROLE ... TO USER ...:
// Neo4j's real privilege grammar (GRANT MATCH {*} ON GRAPH * ...) is
// fine-grained but doesn't map onto this interface's flat
// (privilege, database, schema, table) shape, so privilege is treated as the
// name of an existing role to attach to username instead — database/schema/
// table are ignored, a role grant isn't scoped to any of those levels the
// way a relational GRANT is. Enterprise-only, same caveat as ListUsers.
func (d *Neo4jDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, `GRANT ROLE $role TO $user`,
		map[string]any{"role": privilege, "user": username},
		neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

// RevokePrivilege implements UserManager as REVOKE ROLE ... FROM USER ...,
// the counterpart of GrantPrivilege above.
func (d *Neo4jDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := neo4j.ExecuteQuery(ctx, d.driver, `REVOKE ROLE $role FROM $user`,
		map[string]any{"role": privilege, "user": username},
		neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("system"))
	return err
}

func (d *Neo4jDriver) Close() error {
	return d.driver.Close(context.Background())
}

func cypherEscapeLabel(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}
