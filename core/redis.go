package dbexplorer

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	goredis "github.com/redis/go-redis/v9"
)

func init() {
	RegisterKVDriver("redis", newRedisDriver)
}

// RedisDriver implements KVDriver. Redis' 16 numbered databases (0-15 by
// default) stand in for "databases" — ListDatabases reports which ones
// actually have keys (via INFO keyspace) rather than a fixed 0-15 list,
// since most deployments only use db0.
type RedisDriver struct {
	params ConnParams

	mu      sync.Mutex
	clients map[int]*goredis.Client // one client per selected DB index
}

func newRedisDriver(ctx context.Context, id string, params ConnParams) (KVDriver, error) {
	d := &RedisDriver{params: params, clients: map[int]*goredis.Client{}}
	client, err := d.client(0)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx).Err(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *RedisDriver) client(db int) (*goredis.Client, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if c, ok := d.clients[db]; ok {
		return c, nil
	}

	host := d.params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	opts := &goredis.Options{
		Addr:     fmt.Sprintf("%s:%d", host, d.params.Port),
		Username: d.params.User,
		Password: d.params.Password,
		DB:       db,
	}
	if d.params.Dial != nil {
		opts.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.params.Dial(network, addr)
		}
	}
	c := goredis.NewClient(opts)
	d.clients[db] = c
	return c, nil
}

func dbIndex(database string) int {
	n, err := strconv.Atoi(database)
	if err != nil {
		return 0
	}
	return n
}

func (d *RedisDriver) ListDatabases(ctx context.Context) ([]string, error) {
	client, err := d.client(0)
	if err != nil {
		return nil, err
	}
	info, err := client.Info(ctx, "keyspace").Result()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(info, "\r\n") {
		if strings.HasPrefix(line, "db") {
			// e.g. "db0:keys=12,expires=0,avg_ttl=0"
			name := line[:strings.Index(line, ":")]
			out = append(out, strings.TrimPrefix(name, "db"))
		}
	}
	if len(out) == 0 {
		out = []string{"0"}
	}
	return out, nil
}

func (d *RedisDriver) ListKeys(ctx context.Context, database, pattern string) ([]string, error) {
	client, err := d.client(dbIndex(database))
	if err != nil {
		return nil, err
	}
	if pattern == "" {
		pattern = "*"
	}
	var keys []string
	iter := client.Scan(ctx, 0, pattern, 500).Iterator()
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
		if len(keys) >= 500 {
			break
		}
	}
	return keys, iter.Err()
}

func (d *RedisDriver) GetValue(ctx context.Context, database, key string) (KVValue, error) {
	client, err := d.client(dbIndex(database))
	if err != nil {
		return KVValue{}, err
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		return KVValue{}, err
	}
	ttlSeconds := int64(-1)
	if ttl > 0 {
		ttlSeconds = int64(ttl.Seconds())
	}

	typ, err := client.Type(ctx, key).Result()
	if err != nil {
		return KVValue{}, err
	}

	switch typ {
	case "string":
		v, err := client.Get(ctx, key).Result()
		if err != nil {
			return KVValue{}, err
		}
		return KVValue{Type: typ, TTL: ttlSeconds, Value: v}, nil
	case "list":
		v, err := client.LRange(ctx, key, 0, 999).Result()
		if err != nil {
			return KVValue{}, err
		}
		return jsonKVValue(typ, ttlSeconds, v)
	case "hash":
		v, err := client.HGetAll(ctx, key).Result()
		if err != nil {
			return KVValue{}, err
		}
		return jsonKVValue(typ, ttlSeconds, v)
	case "set":
		v, err := client.SMembers(ctx, key).Result()
		if err != nil {
			return KVValue{}, err
		}
		return jsonKVValue(typ, ttlSeconds, v)
	case "zset":
		v, err := client.ZRangeWithScores(ctx, key, 0, 999).Result()
		if err != nil {
			return KVValue{}, err
		}
		return jsonKVValue(typ, ttlSeconds, v)
	case "none":
		return KVValue{Type: "none", TTL: -2}, nil
	default:
		return KVValue{Type: typ, TTL: ttlSeconds, Value: fmt.Sprintf("(tipo %q no soportado para vista previa)", typ)}, nil
	}
}

func jsonKVValue(typ string, ttl int64, v any) (KVValue, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return KVValue{}, err
	}
	return KVValue{Type: typ, TTL: ttl, Value: string(b)}, nil
}

func (d *RedisDriver) SetValue(ctx context.Context, database, key, value string) error {
	client, err := d.client(dbIndex(database))
	if err != nil {
		return err
	}
	return client.Set(ctx, key, value, 0).Err()
}

func (d *RedisDriver) DeleteKey(ctx context.Context, database, key string) error {
	client, err := d.client(dbIndex(database))
	if err != nil {
		return err
	}
	return client.Del(ctx, key).Err()
}

// CreateDatabase/DropDatabase are unsupported: Redis' 16 numbered databases
// always exist (there's nothing to "create"), and the closest analog to
// "drop" would be FLUSHDB — a data wipe, not a structural drop — so we don't
// conflate the two here.
func (d *RedisDriver) CreateDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

func (d *RedisDriver) DropDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

// CreateContainer/DropContainer are unsupported: Redis has a flat key space
// with no grouping unit under a numbered database.
func (d *RedisDriver) CreateContainer(ctx context.Context, database, container string) error {
	return ErrUnsupported
}

func (d *RedisDriver) DropContainer(ctx context.Context, database, container string) error {
	return ErrUnsupported
}

// BackupDatabase exports every key in database as NDJSON, reusing ListKeys
// (pattern "*") and GetValue's type-aware rendering.
func (d *RedisDriver) BackupDatabase(ctx context.Context, database string) (string, error) {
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

func (d *RedisDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: false,
		DropDatabase:   false,
		CreateSchema:   false,
		DropSchema:     false,
		CreateTable:    false,
		DropTable:      false,
		Backup:         true,
		Restore:        true,
	}
}

// Explainer is deliberately NOT implemented for Redis: Redis commands aren't
// a query language with a plan to explain (no optimizer, no EXPLAIN
// equivalent) — there's no natural fit for this interface here.

// redisInfoField pulls one "key:value" field out of a raw INFO response
// (CRLF-separated lines, "# Section" headers, "key:value" data lines).
func redisInfoField(info, field string) string {
	prefix := field + ":"
	for _, line := range strings.Split(info, "\r\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}

func redisInfoFloat(info, field string) float64 {
	v, _ := strconv.ParseFloat(redisInfoField(info, field), 64)
	return v
}

// Stats implements StatsProvider via INFO, run against the default (db0)
// client — Stats takes no database argument, and INFO itself reports
// server-wide figures rather than per-database ones.
func (d *RedisDriver) Stats(ctx context.Context) (EngineStats, error) {
	client, err := d.client(0)
	if err != nil {
		return EngineStats{}, err
	}
	info, err := client.Info(ctx).Result()
	if err != nil {
		return EngineStats{}, err
	}
	hits := redisInfoFloat(info, "keyspace_hits")
	misses := redisInfoFloat(info, "keyspace_misses")
	hitRatio := 0.0
	if hits+misses > 0 {
		hitRatio = hits / (hits + misses) * 100
	}
	return EngineStats{Metrics: []StatMetric{
		{Label: "Clientes conectados", Value: redisInfoFloat(info, "connected_clients"), Unit: "count"},
		{Label: "Memoria usada", Value: redisInfoFloat(info, "used_memory") / (1024 * 1024), Unit: "MB"},
		{Label: "Operaciones/seg", Value: redisInfoFloat(info, "instantaneous_ops_per_sec"), Unit: "/s"},
		{Label: "Cache hit ratio", Value: hitRatio, Unit: "%"},
		{Label: "Uptime", Value: redisInfoFloat(info, "uptime_in_seconds"), Unit: "s"},
	}}, nil
}

// redisClientListFields parses one CLIENT LIST line's space-separated
// key=value fields into a map.
func redisClientListFields(line string) map[string]string {
	out := map[string]string{}
	for _, field := range strings.Fields(line) {
		kv := strings.SplitN(field, "=", 2)
		if len(kv) == 2 {
			out[kv[0]] = kv[1]
		}
	}
	return out
}

// ListSessions implements SessionManager via CLIENT LIST, which reports
// every connected client server-wide (not scoped to one selected database).
func (d *RedisDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	client, err := d.client(0)
	if err != nil {
		return nil, err
	}
	raw, err := client.ClientList(ctx).Result()
	if err != nil {
		return nil, err
	}
	var out []SessionInfo
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := redisClientListFields(line)
		ageSec, _ := strconv.ParseInt(f["age"], 10, 64)
		out = append(out, SessionInfo{
			ID:         f["id"],
			User:       f["user"],
			Client:     f["addr"],
			Database:   f["db"],
			State:      f["cmd"],
			DurationMs: ageSec * 1000,
		})
	}
	return out, nil
}

// KillSession implements SessionManager via CLIENT KILL ID <id>.
func (d *RedisDriver) KillSession(ctx context.Context, id string) error {
	client, err := d.client(0)
	if err != nil {
		return err
	}
	return client.ClientKillByFilter(ctx, "ID", id).Err()
}

// redisACLListEntry parses one ACL LIST line: the first token is the
// username, the rest are ACL rule tokens ("on"/"off", "nopass", "~pattern",
// "+cmd", "-cmd", "+@category", ...).
func redisACLListEntry(line string) (username string, rules []string) {
	tokens := strings.Fields(line)
	if len(tokens) == 0 {
		return "", nil
	}
	return tokens[0], tokens[1:]
}

// ListUsers implements UserManager via ACL LIST (Redis 6+). Roles carries
// the raw ACL rule tokens for that user (there's no separate "role" concept
// in Redis ACL beyond the rule set itself); Superuser is heuristically true
// when the rules include the built-in "allkeys"/"allcommands"-equivalent
// "+@all" grant.
func (d *RedisDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	client, err := d.client(0)
	if err != nil {
		return nil, err
	}
	lines, err := client.Do(ctx, "acl", "list").StringSlice()
	if err != nil {
		return nil, err
	}
	out := make([]UserInfo, 0, len(lines))
	for _, line := range lines {
		username, rules := redisACLListEntry(line)
		if username == "" {
			continue
		}
		superuser := false
		for _, r := range rules {
			if r == "+@all" || username == "default" {
				superuser = true
			}
		}
		out = append(out, UserInfo{Name: username, Roles: rules, Superuser: superuser})
	}
	return out, nil
}

// CreateUser implements UserManager via ACL SETUSER, enabling the user and
// granting a permissive default (all keys, all commands) so the account is
// immediately usable — narrower access is expected to follow via
// GrantPrivilege/RevokePrivilege using ACL rule tokens.
func (d *RedisDriver) CreateUser(ctx context.Context, username, password string) error {
	client, err := d.client(0)
	if err != nil {
		return err
	}
	return client.Do(ctx, "acl", "setuser", username, "on", ">"+password, "~*", "+@all").Err()
}

// DropUser implements UserManager via ACL DELUSER.
func (d *RedisDriver) DropUser(ctx context.Context, username string) error {
	client, err := d.client(0)
	if err != nil {
		return err
	}
	return client.Do(ctx, "acl", "deluser", username).Err()
}

// GrantPrivilege implements UserManager via ACL SETUSER <user> +<privilege>.
// Redis ACL rules use their own +/- prefixed syntax rather than SQL-style
// GRANT, so `privilege` here is expected to already be a Redis ACL rule
// token without its sign ("get", "@read", "@write", ...) — the "+" is
// prepended here. database/schema/table are ignored: Redis ACL rules don't
// scope by database/schema/table, only by key pattern and command/category.
func (d *RedisDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	client, err := d.client(0)
	if err != nil {
		return err
	}
	return client.Do(ctx, "acl", "setuser", username, "+"+strings.TrimLeft(privilege, "+-")).Err()
}

// RevokePrivilege implements UserManager via ACL SETUSER <user> -<privilege>
// — see GrantPrivilege for the ACL-rule-token mapping this mirrors.
func (d *RedisDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	client, err := d.client(0)
	if err != nil {
		return err
	}
	return client.Do(ctx, "acl", "setuser", username, "-"+strings.TrimLeft(privilege, "+-")).Err()
}

func (d *RedisDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.clients {
		c.Close()
	}
	return nil
}
