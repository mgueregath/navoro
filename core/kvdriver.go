package dbexplorer

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"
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

	// CreateDatabase/DropDatabase/CreateContainer/DropContainer/
	// BackupDatabase mirror Driver's DDL/backup surface (core/ddl.go) for
	// key-value engines. "Container" is the engine's own grouping unit one
	// level under "database" where it has one (Mongo: collection); engines
	// without such a level (Redis, Elasticsearch) return ErrUnsupported.
	// Capabilities reports which operations are actually implemented.
	CreateDatabase(ctx context.Context, name string) error
	DropDatabase(ctx context.Context, name string) error
	CreateContainer(ctx context.Context, database, container string) error
	DropContainer(ctx context.Context, database, container string) error
	BackupDatabase(ctx context.Context, database string) (string, error)
	Capabilities() Capabilities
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

// KVBackupEntry is one exported key, in the NDJSON format BackupDatabase
// implementations write and KVRestore reads back — one JSON object per
// line, in the same shape KVValue already uses for a single key's value.
type KVBackupEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

// encodeKVBackupNDJSON renders entries as newline-delimited JSON, the format
// every KVDriver.BackupDatabase implementation should return.
func encodeKVBackupNDJSON(entries []KVBackupEntry) (string, error) {
	var sb strings.Builder
	for _, e := range entries {
		b, err := json.Marshal(e)
		if err != nil {
			return "", err
		}
		sb.Write(b)
		sb.WriteString("\n")
	}
	return sb.String(), nil
}

// parseKVBackupNDJSON parses a BackupDatabase export back into entries, for
// KVRestore to replay.
func parseKVBackupNDJSON(ndjson string) ([]KVBackupEntry, error) {
	var entries []KVBackupEntry
	scanner := bufio.NewScanner(strings.NewReader(ndjson))
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e KVBackupEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("línea inválida: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, scanner.Err()
}
