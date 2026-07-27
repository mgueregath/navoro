package dbexplorer

import "context"

// Explainer, StatsProvider, SessionManager and UserManager are OPTIONAL
// capabilities — unlike Driver/KVDriver, a driver/kvdriver implementation
// does NOT need to satisfy these. Manager resolves each call with a type
// assertion on the connection's already-stored driver (core/obsapi.go) and
// reports ErrUnsupported when the concrete adapter doesn't implement the
// interface. This keeps engines that genuinely have no equivalent concept
// (e.g. SQLite has no concurrent sessions or users) from needing any stub
// code at all — the alternative (folding these into the mandatory
// Driver/KVDriver interfaces) would force every adapter to grow dead
// ErrUnsupported methods it can never meaningfully implement.

// Explainer runs a query through the engine's own query-plan facility
// (EXPLAIN, EXPLAIN ANALYZE, PROFILE, ...) instead of actually executing it
// for its result set. analyze requests the "really run it and report actual
// timings" variant where the engine supports one; implementations without
// that distinction may ignore it.
type Explainer interface {
	Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error)
}

// StatMetric is one point-in-time numeric reading from StatsProvider.Stats.
// Unit is a short free-form label the frontend displays alongside Value
// ("MB", "ms", "%", "/s", "count", ...) — engines expose wildly different
// metrics, so this stays a flexible list rather than a fixed schema.
type StatMetric struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

// EngineStats is a snapshot of engine-reported resource/activity metrics.
// The frontend polls StatsProvider.Stats repeatedly and keeps its own
// rolling history per Label to chart trends — engines only ever need to
// report the current instantaneous reading.
type EngineStats struct {
	Metrics []StatMetric `json:"metrics"`
}

// StatsProvider reports a snapshot of engine-level resource/activity
// metrics (active connections, cache hit ratio, database size, ...).
type StatsProvider interface {
	Stats(ctx context.Context) (EngineStats, error)
}

// SessionInfo describes one active session/connection/process on the
// connected database engine's own server — NOT one of navoro's own open
// connections (see Manager.conns/kvConns for that, an unrelated concept).
// Fields that don't apply to a given engine are left as their zero value.
type SessionInfo struct {
	ID         string `json:"id"`
	User       string `json:"user"`
	Client     string `json:"client"`
	Database   string `json:"database"`
	State      string `json:"state"`
	Query      string `json:"query"`
	DurationMs int64  `json:"durationMs"`
}

// SessionManager lists and terminates sessions on the connected engine's
// own server. KillSession is a destructive, irreversible action against
// possibly-unrelated client work — callers must confirm before invoking it.
type SessionManager interface {
	ListSessions(ctx context.Context) ([]SessionInfo, error)
	KillSession(ctx context.Context, id string) error
}

// UserInfo describes one database-engine-level user/role account — wholly
// separate from vault.DBConnection (navoro's own saved-connection
// credentials used to connect in the first place).
type UserInfo struct {
	Name      string   `json:"name"`
	Roles     []string `json:"roles"`
	Superuser bool     `json:"superuser"`
}

// UserManager manages database-engine-level user accounts and privileges.
// Privilege is free text in the target engine's own grant vocabulary
// ("SELECT", "ALL", "readWrite", ...) rather than a fixed enum, since that
// vocabulary differs completely across engines. database/schema/table are
// the privilege's scope; engines that don't distinguish a level ignore the
// corresponding empty/irrelevant argument.
type UserManager interface {
	ListUsers(ctx context.Context) ([]UserInfo, error)
	CreateUser(ctx context.Context, username, password string) error
	DropUser(ctx context.Context, username string) error
	GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error
	RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error
}

// GrantInfo is one privilege a user currently holds, as reported by
// PrivilegeLister — Schema/Table are "" when the privilege was found at a
// coarser level (a whole database) rather than a specific schema/table.
type GrantInfo struct {
	Database  string `json:"database"`
	Schema    string `json:"schema"`
	Table     string `json:"table"`
	Privilege string `json:"privilege"`
}

// PrivilegeLister reports which privileges a user currently holds, so the
// frontend can show real state (a checked box = an actual grant) instead of
// a blind "what to apply" form. This is a separate, optional interface from
// UserManager because introspecting *current* grants is meaningfully harder
// than issuing a GRANT/REVOKE statement for several engines — implement it
// only where the engine's own catalog makes this reliable (Postgres,
// MySQL); engines without it simply don't implement this interface, and
// the frontend falls back to an unchecked "select what to grant" form.
type PrivilegeLister interface {
	ListGrants(ctx context.Context, username string) ([]GrantInfo, error)
}
