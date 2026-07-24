package dbexplorer

import (
	"context"
	"fmt"
)

// KVValue is a single key's value, normalized across Redis' data types (and
// future KVDriver implementations) for the frontend's key browser.
type KVValue struct {
	Type  string `json:"type"`  // "string" | "list" | "hash" | "set" | "zset"
	TTL   int64  `json:"ttl"`   // seconds until expiry, -1 = no expiry, -2 = key doesn't exist
	Value string `json:"value"` // raw string for "string"; JSON-encoded array/object otherwise
}

// KVDriver is the interface non-relational, key-value-style engines
// implement — a parallel track to Driver (see driver.go) for engines where
// "connection → databases → schemas → tables → columns" doesn't apply.
// Redis is the first implementation (redis.go); Mongo/Elasticsearch/
// Cassandra/Neo4j can follow the same shape later, reinterpreting "key" as
// their own primary browsing unit (document ID, row key, node ID, ...).
type KVDriver interface {
	ListDatabases(ctx context.Context) ([]string, error)
	ListKeys(ctx context.Context, database, pattern string) ([]string, error)
	GetValue(ctx context.Context, database, key string) (KVValue, error)
	SetValue(ctx context.Context, database, key, value string) error
	DeleteKey(ctx context.Context, database, key string) error
	Close() error
}

// KVDriverFactory constructs and connects a KVDriver, verifying
// connectivity before returning.
type KVDriverFactory func(ctx context.Context, id string, params ConnParams) (KVDriver, error)

var kvDrivers = map[string]KVDriverFactory{}

// RegisterKVDriver registers a key-value engine under a normalized name.
// Called from each KV driver file's init().
func RegisterKVDriver(name string, factory KVDriverFactory) {
	kvDrivers[name] = factory
}

func lookupKVDriver(name string) (KVDriverFactory, error) {
	factory, ok := kvDrivers[name]
	if !ok {
		return nil, fmt.Errorf("tipo de base de datos no soportado: %s", name)
	}
	return factory, nil
}

// IsKVEngine reports whether a normalized engine name is key-value (Redis)
// rather than relational — the frontend uses App.GetFeatures-style info to
// decide whether to render the table tree or the key browser.
func IsKVEngine(normalizedType string) bool {
	_, ok := kvDrivers[normalizedType]
	return ok
}
