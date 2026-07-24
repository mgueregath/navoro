package dbexplorer

import (
	"context"
	"fmt"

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
