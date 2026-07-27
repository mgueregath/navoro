package dbexplorer

import (
	"context"
	"fmt"
	"net"
	nethttp "net/http"
	"strings"
	"time"

	influxdb2 "github.com/influxdata/influxdb-client-go/v2"
	"github.com/influxdata/influxdb-client-go/v2/domain"
)

func init() {
	RegisterDriver("influxdb2", newInfluxDB2Driver)
}

// InfluxDB2Driver implements Driver for InfluxDB 2.x. Unlike InfluxDB 3.x
// (SQL, see influxdb3.go), 2.x only speaks Flux — a functional query
// language, not SQL. Its Query method therefore expects Flux text, not SQL;
// the frontend has no per-engine language switch, it's just a plain text
// editor either way. "Organization" (ConnParams.Database) scopes every
// call; buckets stand in for "databases", and measurements (found via the
// influxdata/influxdb/schema Flux package) stand in for "tables".
type InfluxDB2Driver struct {
	client influxdb2.Client
	org    string
}

func newInfluxDB2Driver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 8086
	}
	opts := influxdb2.DefaultOptions()
	if params.Dial != nil {
		transport := &nethttp.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return params.Dial(network, addr)
			},
		}
		opts.SetHTTPClient(&nethttp.Client{Transport: transport})
	}
	client := influxdb2.NewClientWithOptions(fmt.Sprintf("http://%s:%d", host, port), params.Password, opts)
	if ok, err := client.Ping(ctx); err != nil || !ok {
		client.Close()
		if err == nil {
			err = fmt.Errorf("influxdb2: server not reachable")
		}
		return nil, err
	}
	return &InfluxDB2Driver{client: client, org: params.Database}, nil
}

func (d *InfluxDB2Driver) ListDatabases(ctx context.Context) ([]string, error) {
	buckets, err := d.client.BucketsAPI().FindBucketsByOrgName(ctx, d.org)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range *buckets {
		out = append(out, b.Name)
	}
	return out, nil
}

func (d *InfluxDB2Driver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"default"}, nil
}

func (d *InfluxDB2Driver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	flux := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.measurements(bucket: %q)`, database)
	return d.fluxFirstColumn(ctx, flux, "_value")
}

func (d *InfluxDB2Driver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	fields := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.fieldKeys(bucket: %q, predicate: (r) => r._measurement == %q)`, database, table)
	fieldNames, err := d.fluxFirstColumn(ctx, fields, "_value")
	if err != nil {
		return nil, err
	}
	tags := fmt.Sprintf(`import "influxdata/influxdb/schema"
schema.tagKeys(bucket: %q, predicate: (r) => r._measurement == %q)`, database, table)
	tagNames, _ := d.fluxFirstColumn(ctx, tags, "_value")

	cols := []QueryColumn{{Name: "time", DataType: "timestamp", Key: "PK"}}
	for _, t := range tagNames {
		if t == "_measurement" || t == "_field" || t == "_time" || t == "_value" {
			continue
		}
		cols = append(cols, QueryColumn{Name: t, DataType: "tag"})
	}
	for _, f := range fieldNames {
		cols = append(cols, QueryColumn{Name: f, DataType: "field", Nullable: true})
	}
	return cols, nil
}

func (d *InfluxDB2Driver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	// InfluxDB has no user-managed secondary indexes (tags are auto-indexed).
	return nil, nil
}

func (d *InfluxDB2Driver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	return nil, nil
}

func (d *InfluxDB2Driver) fluxFirstColumn(ctx context.Context, flux, field string) ([]string, error) {
	result, err := d.client.QueryAPI(d.org).Query(ctx, flux)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	var out []string
	for result.Next() {
		if v, ok := result.Record().ValueByKey(field).(string); ok {
			out = append(out, v)
		}
	}
	return out, result.Err()
}

func (d *InfluxDB2Driver) Query(ctx context.Context, database, flux string) QueryResult {
	result, err := d.client.QueryAPI(d.org).Query(ctx, flux)
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	defer result.Close()

	var cols []string
	seen := map[string]bool{}
	var res QueryResult
	for result.Next() {
		values := result.Record().Values()
		if len(cols) == 0 {
			for k := range values {
				if !seen[k] {
					seen[k] = true
					cols = append(cols, k)
				}
			}
			res.Columns = cols
		}
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = toString(values[c])
		}
		res.Rows = append(res.Rows, row)
	}
	if err := result.Err(); err != nil {
		return QueryResult{Error: err.Error()}
	}
	res.RowCount = len(res.Rows)
	return res
}

// CreateDatabase creates a bucket (InfluxDB2's "database") in the fixed
// organization this connection is scoped to.
func (d *InfluxDB2Driver) CreateDatabase(ctx context.Context, name string) error {
	org, err := d.client.OrganizationsAPI().FindOrganizationByName(ctx, d.org)
	if err != nil {
		return err
	}
	_, err = d.client.BucketsAPI().CreateBucketWithNameWithID(ctx, *org.Id, name)
	return err
}

// DropDatabase deletes a bucket by name.
func (d *InfluxDB2Driver) DropDatabase(ctx context.Context, name string) error {
	bucket, err := d.client.BucketsAPI().FindBucketByName(ctx, name)
	if err != nil {
		return err
	}
	return d.client.BucketsAPI().DeleteBucketWithID(ctx, *bucket.Id)
}

// CreateSchema/DropSchema: schema is the fixed constant "default" for this
// engine, there's nothing to create or drop.
func (d *InfluxDB2Driver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *InfluxDB2Driver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

// CreateTable/DropTable: measurements have no DDL in InfluxDB — they appear
// implicitly the first time a point is written to them, and there is no
// "drop this measurement" API distinct from deleting its data.
func (d *InfluxDB2Driver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	return ErrUnsupported
}

func (d *InfluxDB2Driver) DropTable(ctx context.Context, database, schema, table string) error {
	return ErrUnsupported
}

// BackupTable is not implemented: this app's Restore model replays a backup
// as a script of statements through the generic Query method, but InfluxDB2
// only understands Flux (a query/read language) — there is no Flux
// "statement" that inserts a single row of line-protocol data, and driving
// arbitrary line-protocol writes through the Query text box would be a
// different, incompatible restore mechanism. Rather than fake a backup
// format Restore can't actually replay, we report this engine as
// non-backupable/restorable via Capabilities.
func (d *InfluxDB2Driver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	return "", ErrUnsupported
}

func (d *InfluxDB2Driver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: false, DropSchema: false,
		CreateTable: false, DropTable: false,
		Backup: false, Restore: false,
	}
}

// Explainer is intentionally NOT implemented: Flux is a functional
// query/read language with no EXPLAIN or query-plan facility comparable to
// SQL's — there's nothing to hand back beyond re-running the Flux itself.

// Stats implements StatsProvider using the two lightweight endpoints the
// existing client already wraps: Ready (server uptime, via "started") and
// Health (overall server status). This is a much smaller surface than the
// admin/monitoring APIs InfluxDB Cloud exposes, but it's what a stock
// InfluxDB2 OSS deployment actually offers without extra setup.
func (d *InfluxDB2Driver) Stats(ctx context.Context) (EngineStats, error) {
	var metrics []StatMetric

	if ready, err := d.client.Ready(ctx); err == nil && ready != nil && ready.Started != nil {
		metrics = append(metrics, StatMetric{
			Label: "Tiempo activo (uptime)",
			Value: time.Since(*ready.Started).Seconds(),
			Unit:  "s",
		})
	}

	if health, err := d.client.Health(ctx); err == nil && health != nil {
		healthy := 0.0
		if health.Status == domain.HealthCheckStatusPass {
			healthy = 1.0
		}
		metrics = append(metrics, StatMetric{Label: "Servidor saludable", Value: healthy, Unit: "bool"})
	}

	if len(metrics) == 0 {
		return EngineStats{}, fmt.Errorf("influxdb2: /health y /ready no respondieron")
	}
	return EngineStats{Metrics: metrics}, nil
}

// SessionManager is intentionally NOT implemented: this adapter models
// "databases" as buckets read via one-shot Flux queries, there is no
// per-connection/session concept exposed here the way pg_stat_activity or a
// process list would be.

// influxPrivilegeActions maps a free-text privilege string (as passed
// through UserManager.GrantPrivilege/RevokePrivilege) onto InfluxDB2's own
// read/write permission actions. Unrecognized/empty input defaults to
// read-only, the least surprising choice for a typo'd privilege name.
func influxPrivilegeActions(privilege string) []domain.PermissionAction {
	p := strings.ToLower(strings.TrimSpace(privilege))
	switch {
	case p == "all" || p == "readwrite" || p == "read-write" || (strings.Contains(p, "read") && strings.Contains(p, "write")):
		return []domain.PermissionAction{domain.PermissionActionRead, domain.PermissionActionWrite}
	case strings.Contains(p, "write"):
		return []domain.PermissionAction{domain.PermissionActionWrite}
	default:
		return []domain.PermissionAction{domain.PermissionActionRead}
	}
}

// ListUsers implements UserManager via the Users API. InfluxDB2 has no
// per-user "superuser" flag or role list the way Postgres does — its access
// model is organization membership plus token permissions — so Roles/
// Superuser are left at their zero value here.
func (d *InfluxDB2Driver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	users, err := d.client.UsersAPI().GetUsers(ctx)
	if err != nil {
		return nil, err
	}
	var out []UserInfo
	if users != nil {
		for _, u := range *users {
			out = append(out, UserInfo{Name: u.Name})
		}
	}
	return out, nil
}

// CreateUser implements UserManager. InfluxDB2 API access is token-based,
// not password-based (see AuthorizationsAPI/GrantPrivilege below) — but the
// server does separately support username/password sign-in (used by its own
// UI/CLI), so when a password is supplied here we set it on the new user via
// UpdateUserPasswordWithID rather than silently discarding it; an empty
// password just creates the bare user record.
func (d *InfluxDB2Driver) CreateUser(ctx context.Context, username, password string) error {
	user, err := d.client.UsersAPI().CreateUserWithName(ctx, username)
	if err != nil {
		return err
	}
	if password == "" || user.Id == nil {
		return nil
	}
	return d.client.UsersAPI().UpdateUserPasswordWithID(ctx, *user.Id, password)
}

// DropUser implements UserManager.
func (d *InfluxDB2Driver) DropUser(ctx context.Context, username string) error {
	user, err := d.client.UsersAPI().FindUserByName(ctx, username)
	if err != nil {
		return err
	}
	return d.client.UsersAPI().DeleteUser(ctx, user)
}

// GrantPrivilege implements UserManager by creating a new API token
// (Authorization) scoped to the given bucket ("database") and owned by
// username, with read/write actions derived from privilege. schema/table are
// ignored: InfluxDB2 permissions are bucket-granular, it has no concept of a
// schema or table beneath that.
func (d *InfluxDB2Driver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	bucket, err := d.client.BucketsAPI().FindBucketByName(ctx, database)
	if err != nil {
		return err
	}
	user, err := d.client.UsersAPI().FindUserByName(ctx, username)
	if err != nil {
		return err
	}
	org, err := d.client.OrganizationsAPI().FindOrganizationByName(ctx, d.org)
	if err != nil {
		return err
	}
	actions := influxPrivilegeActions(privilege)
	perms := make([]domain.Permission, len(actions))
	for i, a := range actions {
		perms[i] = domain.Permission{
			Action:   a,
			Resource: domain.Resource{Type: domain.ResourceTypeBuckets, Id: bucket.Id, OrgID: org.Id},
		}
	}
	auth := &domain.Authorization{
		OrgID:       org.Id,
		UserID:      user.Id,
		Permissions: &perms,
	}
	_, err = d.client.AuthorizationsAPI().CreateAuthorization(ctx, auth)
	return err
}

// RevokePrivilege implements UserManager: since InfluxDB2 privileges live on
// per-token Authorizations rather than being attached directly to a user,
// "revoke" here deletes every one of username's existing authorizations that
// is scoped solely to this bucket — the counterpart of the tokens
// GrantPrivilege creates. privilege itself isn't consulted: a bucket-scoped
// token grants exactly the actions it was created with, there's no partial
// "read but not write" token to narrow.
func (d *InfluxDB2Driver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	bucket, err := d.client.BucketsAPI().FindBucketByName(ctx, database)
	if err != nil {
		return err
	}
	auths, err := d.client.AuthorizationsAPI().FindAuthorizationsByUserName(ctx, username)
	if err != nil {
		return err
	}
	if auths == nil {
		return nil
	}
	for _, auth := range *auths {
		if auth.Permissions == nil || len(*auth.Permissions) == 0 {
			continue
		}
		scopedToBucket := true
		for _, p := range *auth.Permissions {
			if p.Resource.Type != domain.ResourceTypeBuckets || p.Resource.Id == nil || bucket.Id == nil || *p.Resource.Id != *bucket.Id {
				scopedToBucket = false
				break
			}
		}
		if scopedToBucket {
			if err := d.client.AuthorizationsAPI().DeleteAuthorization(ctx, &auth); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *InfluxDB2Driver) Close() error {
	d.client.Close()
	return nil
}
