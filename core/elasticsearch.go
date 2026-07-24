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

func (d *ElasticsearchDriver) Close() error {
	return nil
}
