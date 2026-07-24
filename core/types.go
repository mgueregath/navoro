package dbexplorer

// QueryColumn describes a single column returned by GetColumns.
type QueryColumn struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default"`
	Key      string `json:"key"`
}

// QueryResult is the tabular result of a Query call. Graph is populated
// alongside the tabular Columns/Rows (never instead of) for engines whose
// results carry graph structure, e.g. Neo4j nodes/relationships/paths — the
// frontend uses it to offer a node-link visualization next to the table.
type QueryResult struct {
	Columns  []string   `json:"columns"`
	Rows     [][]string `json:"rows"`
	RowCount int        `json:"rowCount"`
	Error    string     `json:"error"`
	Graph    *GraphData `json:"graph,omitempty"`
}

// GraphNode is a single node in a GraphData result.
type GraphNode struct {
	ID     string         `json:"id"`
	Labels []string       `json:"labels"`
	Props  map[string]any `json:"props"`
}

// GraphEdge is a single relationship in a GraphData result.
type GraphEdge struct {
	ID    string         `json:"id"`
	Type  string         `json:"type"`
	From  string         `json:"from"`
	To    string         `json:"to"`
	Props map[string]any `json:"props"`
}

// GraphData is a deduplicated node-link view extracted from a query result,
// for engines that return graph-shaped data (see QueryResult.Graph).
type GraphData struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// Index describes a single index on a table, returned by GetIndexes.
type Index struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

// ForeignKey describes a single foreign key column, returned by GetForeignKeys.
type ForeignKey struct {
	Name      string `json:"name"`
	Column    string `json:"column"`
	RefTable  string `json:"refTable"`
	RefColumn string `json:"refColumn"`
}
