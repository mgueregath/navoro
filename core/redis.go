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

func (d *RedisDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.clients {
		c.Close()
	}
	return nil
}
