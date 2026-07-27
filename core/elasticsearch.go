package dbexplorer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"

	elasticsearch "github.com/elastic/go-elasticsearch/v8"
)

func init() {
	RegisterKVDriver("elasticsearch", newElasticsearchDriver)
}

// ElasticsearchDriver implements KVDriver. An index is Elasticsearch's
// "database"; a document ID is the "key". Unlike Redis there's no cheap
// SCAN — ListKeys runs a _search (match_all, or a wildcard query on _id
// when pattern is set) bounded to 500 hits, which is a real query, not an
// instant listing.
type ElasticsearchDriver struct {
	client *elasticsearch.Client
}

func newElasticsearchDriver(ctx context.Context, id string, params ConnParams) (KVDriver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 9200
	}
	cfg := elasticsearch.Config{
		Addresses: []string{fmt.Sprintf("http://%s:%d", host, port)},
		Username:  params.User,
		Password:  params.Password,
	}
	if params.Dial != nil {
		cfg.Transport = &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return params.Dial(network, addr)
			},
		}
	}
	client, err := elasticsearch.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	res, err := client.Ping(client.Ping.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.IsError() {
		return nil, fmt.Errorf("elasticsearch: ping failed: %s", res.String())
	}
	return &ElasticsearchDriver{client: client}, nil
}

func (d *ElasticsearchDriver) do(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, reqBody)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := d.client.Perform(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 && res.StatusCode != 404 {
		return nil, fmt.Errorf("elasticsearch: %s: %s", res.Status, string(data))
	}
	out := map[string]any{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
	}
	out["__status"] = res.StatusCode
	return out, nil
}

func (d *ElasticsearchDriver) ListDatabases(ctx context.Context) ([]string, error) {
	res, err := d.client.Cat.Indices(d.client.Cat.Indices.WithContext(ctx), d.client.Cat.Indices.WithFormat("json"))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var rows []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&rows); err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if name, ok := r["index"].(string); ok {
			out = append(out, name)
		}
	}
	return out, nil
}

func (d *ElasticsearchDriver) ListKeys(ctx context.Context, database, pattern string) ([]string, error) {
	query := map[string]any{"query": map[string]any{"match_all": map[string]any{}}, "size": 500, "_source": false}
	if pattern != "" && pattern != "*" {
		query["query"] = map[string]any{"wildcard": map[string]any{"_id": pattern}}
	}
	out, err := d.do(ctx, http.MethodPost, "/"+database+"/_search", query)
	if err != nil {
		return nil, err
	}
	hits, _ := out["hits"].(map[string]any)
	hitList, _ := hits["hits"].([]any)
	var keys []string
	for _, h := range hitList {
		hm, ok := h.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := hm["_id"].(string); ok {
			keys = append(keys, id)
		}
	}
	return keys, nil
}

func (d *ElasticsearchDriver) GetValue(ctx context.Context, database, key string) (KVValue, error) {
	out, err := d.do(ctx, http.MethodGet, "/"+database+"/_doc/"+key, nil)
	if err != nil {
		return KVValue{}, err
	}
	if status, _ := out["__status"].(int); status == 404 {
		return KVValue{Type: "none", TTL: -2}, nil
	}
	source := out["_source"]
	b, err := json.Marshal(source)
	if err != nil {
		return KVValue{}, err
	}
	return KVValue{Type: "document", TTL: -1, Value: string(b)}, nil
}

func (d *ElasticsearchDriver) SetValue(ctx context.Context, database, key, value string) error {
	var doc any
	if err := json.Unmarshal([]byte(value), &doc); err != nil {
		return fmt.Errorf("el valor debe ser JSON válido: %w", err)
	}
	_, err := d.do(ctx, http.MethodPut, "/"+database+"/_doc/"+key, doc)
	return err
}

func (d *ElasticsearchDriver) DeleteKey(ctx context.Context, database, key string) error {
	_, err := d.do(ctx, http.MethodDelete, "/"+database+"/_doc/"+key, nil)
	return err
}

func (d *ElasticsearchDriver) CreateDatabase(ctx context.Context, name string) error {
	_, err := d.do(ctx, http.MethodPut, "/"+name, nil)
	return err
}

func (d *ElasticsearchDriver) DropDatabase(ctx context.Context, name string) error {
	_, err := d.do(ctx, http.MethodDelete, "/"+name, nil)
	return err
}

// CreateContainer/DropContainer are unsupported: in this mapping an index is
// the "database" and a document is the "key" — there's no grouping level in
// between.
func (d *ElasticsearchDriver) CreateContainer(ctx context.Context, database, container string) error {
	return ErrUnsupported
}

func (d *ElasticsearchDriver) DropContainer(ctx context.Context, database, container string) error {
	return ErrUnsupported
}

// BackupDatabase exports every document in the index as NDJSON, reusing
// ListKeys' bounded (500-hit) _search and GetValue's per-document JSON body.
func (d *ElasticsearchDriver) BackupDatabase(ctx context.Context, database string) (string, error) {
	keys, err := d.ListKeys(ctx, database, "*")
	if err != nil {
		return "", err
	}
	entries := make([]KVBackupEntry, 0, len(keys))
	for _, key := range keys {
		v, err := d.GetValue(ctx, database, key)
		if err != nil {
			return "", err
		}
		if v.Type == "none" {
			continue
		}
		entries = append(entries, KVBackupEntry{Key: key, Value: v.Value, Type: v.Type})
	}
	return encodeKVBackupNDJSON(entries)
}

func (d *ElasticsearchDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true,
		DropDatabase:   true,
		CreateSchema:   false,
		DropSchema:     false,
		CreateTable:    false,
		DropTable:      false,
		Backup:         true,
		Restore:        true,
	}
}

// Explainer is deliberately NOT implemented for Elasticsearch: its _explain
// and _validate/query?explain=true APIs both need a structured Query DSL
// body (a JSON object describing the query), not a plain query string — and
// this adapter's own query surface (ListKeys/GetValue) is document/key
// browsing, not a free-text query box, so there's no single string here for
// Explainer's `query string` parameter to carry a Query DSL into.

func esFloat(m map[string]any, path ...string) float64 {
	var cur any = m
	for _, key := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur, ok = mm[key]
		if !ok {
			return 0
		}
	}
	switch v := cur.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	default:
		return 0
	}
}

// Stats implements StatsProvider via _cluster/stats — cluster-wide, since
// Stats itself takes no index/database argument.
func (d *ElasticsearchDriver) Stats(ctx context.Context) (EngineStats, error) {
	out, err := d.do(ctx, http.MethodGet, "/_cluster/stats", nil)
	if err != nil {
		return EngineStats{}, err
	}
	storeBytes := esFloat(out, "indices", "store", "size_in_bytes")
	return EngineStats{Metrics: []StatMetric{
		{Label: "Documentos", Value: esFloat(out, "indices", "docs", "count"), Unit: "count"},
		{Label: "Índices", Value: esFloat(out, "indices", "count"), Unit: "count"},
		{Label: "Tamaño de almacenamiento", Value: storeBytes / (1024 * 1024), Unit: "MB"},
		{Label: "Nodos", Value: esFloat(out, "nodes", "count", "total"), Unit: "count"},
		{Label: "Shards primarios", Value: esFloat(out, "indices", "shards", "primaries"), Unit: "count"},
	}}, nil
}

// ListSessions implements SessionManager via _tasks, listing in-flight
// search/index tasks across every node (not scoped to one index) — the
// closest analog Elasticsearch has to "sessions".
func (d *ElasticsearchDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	out, err := d.do(ctx, http.MethodGet, "/_tasks?actions=*search*,*index*&detailed=true", nil)
	if err != nil {
		return nil, err
	}
	nodes, _ := out["nodes"].(map[string]any)
	var sessions []SessionInfo
	for nodeID, nodeVal := range nodes {
		node, ok := nodeVal.(map[string]any)
		if !ok {
			continue
		}
		tasks, _ := node["tasks"].(map[string]any)
		for taskID, taskVal := range tasks {
			task, ok := taskVal.(map[string]any)
			if !ok {
				continue
			}
			action, _ := task["action"].(string)
			desc, _ := task["description"].(string)
			runningNanos, _ := task["running_time_in_nanos"].(float64)
			sessions = append(sessions, SessionInfo{
				ID:         nodeID + ":" + taskID,
				State:      action,
				Query:      desc,
				DurationMs: int64(runningNanos / 1e6),
			})
		}
	}
	return sessions, nil
}

// KillSession implements SessionManager via POST /_tasks/{id}/_cancel. id is
// the "node:task_id" form ListSessions reports — only cancellable tasks can
// actually be cancelled, ES's own response reflects that rather than this
// method pre-filtering.
func (d *ElasticsearchDriver) KillSession(ctx context.Context, id string) error {
	_, err := d.do(ctx, http.MethodPost, "/_tasks/"+id+"/_cancel", nil)
	return err
}

// esUserDoc mirrors the fields of a Security API user document we care
// about (GET/PUT /_security/user/{username}).
type esUserDoc struct {
	Roles    []string `json:"roles"`
	Enabled  bool     `json:"enabled"`
	FullName string   `json:"full_name"`
	Metadata any      `json:"metadata"`
	Password string   `json:"password,omitempty"`
}

// ListUsers implements UserManager via the Security API's GET
// /_security/user. This endpoint (and the rest of this interface's methods)
// only works on licensed/security-enabled clusters — on a cluster without
// security enabled, ES itself returns an error (403/"security not enabled")
// which is surfaced to the caller as-is rather than pre-detected here.
func (d *ElasticsearchDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	out, err := d.do(ctx, http.MethodGet, "/_security/user", nil)
	if err != nil {
		return nil, err
	}
	delete(out, "__status")
	users := make([]UserInfo, 0, len(out))
	for name, raw := range out {
		b, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		var u esUserDoc
		if err := json.Unmarshal(b, &u); err != nil {
			continue
		}
		superuser := false
		for _, r := range u.Roles {
			if r == "superuser" {
				superuser = true
			}
		}
		users = append(users, UserInfo{Name: name, Roles: u.Roles, Superuser: superuser})
	}
	return users, nil
}

// CreateUser implements UserManager via PUT /_security/user/{username},
// created with no roles yet (an empty roles array is valid) — roles are
// attached afterward via GrantPrivilege.
func (d *ElasticsearchDriver) CreateUser(ctx context.Context, username, password string) error {
	_, err := d.do(ctx, http.MethodPut, "/_security/user/"+username, map[string]any{
		"password": password,
		"roles":    []string{},
	})
	return err
}

// DropUser implements UserManager via DELETE /_security/user/{username}.
func (d *ElasticsearchDriver) DropUser(ctx context.Context, username string) error {
	_, err := d.do(ctx, http.MethodDelete, "/_security/user/"+username, nil)
	return err
}

// esUserRoles fetches a user's current roles array via GET
// /_security/user/{username}.
func (d *ElasticsearchDriver) esUserRoles(ctx context.Context, username string) ([]string, error) {
	out, err := d.do(ctx, http.MethodGet, "/_security/user/"+username, nil)
	if err != nil {
		return nil, err
	}
	raw, ok := out[username]
	if !ok {
		return nil, fmt.Errorf("elasticsearch: usuario %q no encontrado", username)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var u esUserDoc
	if err := json.Unmarshal(b, &u); err != nil {
		return nil, err
	}
	return u.Roles, nil
}

// GrantPrivilege implements UserManager. Elasticsearch security is
// role-based (a role bundles its own privilege definitions) rather than a
// single ad hoc "grant this one thing" call, so `privilege` here is
// reinterpreted AS a role name: this reads the user's current roles array,
// adds privilege if not already present, and PUTs the whole user document
// back — there's no endpoint to add one role to a user in place.
// database/schema/table are ignored: ES role privileges are defined on the
// role itself (via a separate role definition), not per grant call.
func (d *ElasticsearchDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	roles, err := d.esUserRoles(ctx, username)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r == privilege {
			return nil
		}
	}
	roles = append(roles, privilege)
	_, err = d.do(ctx, http.MethodPut, "/_security/user/"+username, map[string]any{"roles": roles})
	return err
}

// RevokePrivilege implements UserManager — see GrantPrivilege for the
// role-array read-modify-write this mirrors, removing privilege instead of
// adding it.
func (d *ElasticsearchDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	roles, err := d.esUserRoles(ctx, username)
	if err != nil {
		return err
	}
	kept := roles[:0]
	for _, r := range roles {
		if r != privilege {
			kept = append(kept, r)
		}
	}
	_, err = d.do(ctx, http.MethodPut, "/_security/user/"+username, map[string]any{"roles": kept})
	return err
}

func (d *ElasticsearchDriver) Close() error {
	return nil
}
