package dbexplorer

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() {
	RegisterKVDriver("mongodb", newMongoDBDriver)
}

// MongoDBDriver implements KVDriver. MongoDB has three levels (database,
// collection, document) but KVDriver only has two (database, key), so a
// "key" here is a compound "collection/docId" string — ListKeys returns
// these compound keys directly, and Get/Set/DeleteKey split on the first
// "/" to recover the collection and document id.
type MongoDBDriver struct {
	client *mongo.Client
}

func newMongoDBDriver(ctx context.Context, id string, params ConnParams) (KVDriver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 27017
	}
	opts := options.Client().SetHosts([]string{fmt.Sprintf("%s:%d", host, port)})
	if params.User != "" {
		opts.SetAuth(options.Credential{Username: params.User, Password: params.Password})
	}
	if params.Dial != nil {
		opts.SetDialer(mongoDialer{dial: params.Dial})
	}
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx, nil); err != nil {
		client.Disconnect(context.Background())
		return nil, err
	}
	return &MongoDBDriver{client: client}, nil
}

type mongoDialer struct{ dial DialFunc }

func (d mongoDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.dial(network, address)
}

func (d *MongoDBDriver) ListDatabases(ctx context.Context) ([]string, error) {
	names, err := d.client.ListDatabaseNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if n == "admin" || n == "local" || n == "config" {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// ListKeys lists documents across every collection in database, returning
// compound "collection/docId" keys, capped at 500 total.
func (d *MongoDBDriver) ListKeys(ctx context.Context, database, pattern string) ([]string, error) {
	db := d.client.Database(database)
	colls, err := db.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, coll := range colls {
		if len(out) >= 500 {
			break
		}
		filter := bson.M{}
		if pattern != "" && pattern != "*" {
			filter["_id"] = bson.M{"$regex": pattern}
		}
		findOpts := options.Find().SetLimit(int64(500 - len(out))).SetProjection(bson.M{"_id": 1})
		cur, err := db.Collection(coll).Find(ctx, filter, findOpts)
		if err != nil {
			continue
		}
		for cur.Next(ctx) {
			var doc bson.M
			if err := cur.Decode(&doc); err != nil {
				continue
			}
			out = append(out, coll+"/"+idToString(doc["_id"]))
		}
		cur.Close(ctx)
	}
	return out, nil
}

func (d *MongoDBDriver) GetValue(ctx context.Context, database, key string) (KVValue, error) {
	coll, docID, err := splitMongoKey(key)
	if err != nil {
		return KVValue{}, err
	}
	filter, err := mongoIDFilter(docID)
	if err != nil {
		return KVValue{}, err
	}
	var doc bson.M
	err = d.client.Database(database).Collection(coll).FindOne(ctx, filter).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return KVValue{Type: "none", TTL: -2}, nil
	}
	if err != nil {
		return KVValue{}, err
	}
	b, err := bson.MarshalExtJSON(doc, false, false)
	if err != nil {
		return KVValue{}, err
	}
	return KVValue{Type: "document", TTL: -1, Value: string(b)}, nil
}

func (d *MongoDBDriver) SetValue(ctx context.Context, database, key, value string) error {
	coll, docID, err := splitMongoKey(key)
	if err != nil {
		return err
	}
	var doc bson.M
	if err := bson.UnmarshalExtJSON([]byte(value), false, &doc); err != nil {
		return fmt.Errorf("el valor debe ser JSON válido: %w", err)
	}
	filter, err := mongoIDFilter(docID)
	if err != nil {
		return err
	}
	doc["_id"] = filter["_id"]
	_, err = d.client.Database(database).Collection(coll).ReplaceOne(ctx, filter, doc, options.Replace().SetUpsert(true))
	return err
}

func (d *MongoDBDriver) DeleteKey(ctx context.Context, database, key string) error {
	coll, docID, err := splitMongoKey(key)
	if err != nil {
		return err
	}
	filter, err := mongoIDFilter(docID)
	if err != nil {
		return err
	}
	_, err = d.client.Database(database).Collection(coll).DeleteOne(ctx, filter)
	return err
}

// CreateDatabase creates database by creating a placeholder collection in
// it — Mongo otherwise only creates databases lazily on first write, which
// wouldn't give the user an observable "created" effect.
func (d *MongoDBDriver) CreateDatabase(ctx context.Context, name string) error {
	return d.client.Database(name).CreateCollection(ctx, "_placeholder")
}

func (d *MongoDBDriver) DropDatabase(ctx context.Context, name string) error {
	return d.client.Database(name).Drop(ctx)
}

func (d *MongoDBDriver) CreateContainer(ctx context.Context, database, container string) error {
	return d.client.Database(database).CreateCollection(ctx, container)
}

func (d *MongoDBDriver) DropContainer(ctx context.Context, database, container string) error {
	return d.client.Database(database).Collection(container).Drop(ctx)
}

// BackupDatabase exports every document across every collection in database
// as NDJSON, reusing ListKeys' "collection/docId" compound key format and
// GetValue's per-document JSON rendering so the export round-trips through
// SetValue during restore.
func (d *MongoDBDriver) BackupDatabase(ctx context.Context, database string) (string, error) {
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

func (d *MongoDBDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true,
		DropDatabase:   true,
		CreateSchema:   false,
		DropSchema:     false,
		CreateTable:    true,
		DropTable:      true,
		Backup:         true,
		Restore:        true,
	}
}

// Explainer is deliberately NOT implemented for Mongo: navoro's query surface
// for this adapter is key/document browsing (ListKeys/GetValue/SetValue over
// compound "collection/docId" keys), not a free-text query language like SQL
// — there's no single query string here for an EXPLAIN-style call to explain.
// Mongo's own .explain() operates on a find/aggregate command document, which
// doesn't map onto Explainer's plain `query string` parameter.

// Stats implements StatsProvider via serverStatus, run against the admin
// database (serverStatus is cluster/node-wide, not scoped to a particular
// database — Stats itself takes no database argument).
func (d *MongoDBDriver) Stats(ctx context.Context) (EngineStats, error) {
	var status bson.M
	if err := d.client.Database("admin").RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&status); err != nil {
		return EngineStats{}, err
	}
	return EngineStats{Metrics: []StatMetric{
		{Label: "Conexiones activas", Value: bsonNestedFloat(status, "connections", "current"), Unit: "count"},
		{Label: "Conexiones disponibles", Value: bsonNestedFloat(status, "connections", "available"), Unit: "count"},
		{Label: "Memoria residente", Value: bsonNestedFloat(status, "mem", "resident"), Unit: "MB"},
		{Label: "Queries", Value: bsonNestedFloat(status, "opcounters", "query"), Unit: "/s"},
		{Label: "Inserts", Value: bsonNestedFloat(status, "opcounters", "insert"), Unit: "/s"},
		{Label: "Updates", Value: bsonNestedFloat(status, "opcounters", "update"), Unit: "/s"},
		{Label: "Deletes", Value: bsonNestedFloat(status, "opcounters", "delete"), Unit: "/s"},
		{Label: "Uptime", Value: bsonNestedFloat(status, "uptime"), Unit: "s"},
	}}, nil
}

// bsonNestedFloat walks a chain of bson.M keys (as decoded from a RunCommand
// result) and returns the numeric value at the end as a float64, or 0 if any
// step along the path is missing or not numeric. serverStatus/dbStats
// documents are deeply nested and mix int32/int64/float64 depending on the
// field and server version, so this normalizes all of them to float64.
func bsonNestedFloat(doc bson.M, path ...string) float64 {
	var cur any = doc
	for _, key := range path {
		m, ok := cur.(bson.M)
		if !ok {
			return 0
		}
		cur, ok = m[key]
		if !ok {
			return 0
		}
	}
	switch v := cur.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case int:
		return float64(v)
	default:
		return 0
	}
}

// mongoCurrentOp mirrors the subset of currentOp's "inprog" entries we map
// into SessionInfo.
type mongoCurrentOp struct {
	OpID        any    `bson:"opid"`
	Client      string `bson:"client"`
	SecsRunning int64  `bson:"secs_running"`
	NS          string `bson:"ns"`
	Op          string `bson:"op"`
	Query       bson.M `bson:"query"`
	EffectiveU  []struct {
		User string `bson:"user"`
	} `bson:"effectiveUsers"`
}

// ListSessions implements SessionManager via the currentOp admin command,
// which lists in-flight operations across the whole server (not just one
// database).
func (d *MongoDBDriver) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	var result struct {
		InProg []mongoCurrentOp `bson:"inprog"`
	}
	if err := d.client.Database("admin").RunCommand(ctx, bson.D{{Key: "currentOp", Value: 1}}).Decode(&result); err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(result.InProg))
	for _, op := range result.InProg {
		user := ""
		if len(op.EffectiveU) > 0 {
			user = op.EffectiveU[0].User
		}
		query := ""
		if op.Query != nil {
			if b, err := bson.MarshalExtJSON(op.Query, false, false); err == nil {
				query = string(b)
			}
		}
		out = append(out, SessionInfo{
			ID:         idToString(op.OpID),
			User:       user,
			Client:     op.Client,
			Database:   op.NS,
			State:      op.Op,
			Query:      query,
			DurationMs: op.SecsRunning * 1000,
		})
	}
	return out, nil
}

// KillSession implements SessionManager via the killOp admin command. id is
// the opid string as reported by ListSessions.
func (d *MongoDBDriver) KillSession(ctx context.Context, id string) error {
	return d.client.Database("admin").RunCommand(ctx, bson.D{{Key: "killOp", Value: 1}, {Key: "op", Value: id}}).Err()
}

// mongoUserDoc mirrors one entry of usersInfo's "users" array.
type mongoUserDoc struct {
	User  string `bson:"user"`
	Roles []struct {
		Role string `bson:"role"`
	} `bson:"roles"`
}

// ListUsers implements UserManager via usersInfo, run against the admin
// database — ListUsers takes no database argument, and admin is where
// cluster-wide user administration conventionally happens in Mongo.
func (d *MongoDBDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	var result struct {
		Users []mongoUserDoc `bson:"users"`
	}
	if err := d.client.Database("admin").RunCommand(ctx, bson.D{{Key: "usersInfo", Value: 1}}).Decode(&result); err != nil {
		return nil, err
	}
	out := make([]UserInfo, 0, len(result.Users))
	for _, u := range result.Users {
		roles := make([]string, 0, len(u.Roles))
		superuser := false
		for _, r := range u.Roles {
			roles = append(roles, r.Role)
			if r.Role == "root" || r.Role == "dbAdminAnyDatabase" || r.Role == "userAdminAnyDatabase" {
				superuser = true
			}
		}
		out = append(out, UserInfo{Name: u.User, Roles: roles, Superuser: superuser})
	}
	return out, nil
}

// CreateUser implements UserManager via createUser, run against admin with
// an empty roles array — a user with no roles yet is valid in Mongo, and
// roles are attached afterward via GrantPrivilege.
func (d *MongoDBDriver) CreateUser(ctx context.Context, username, password string) error {
	return d.client.Database("admin").RunCommand(ctx, bson.D{
		{Key: "createUser", Value: username},
		{Key: "pwd", Value: password},
		{Key: "roles", Value: bson.A{}},
	}).Err()
}

// DropUser implements UserManager via dropUser, run against admin (see
// ListUsers for why admin is the convention used here).
func (d *MongoDBDriver) DropUser(ctx context.Context, username string) error {
	return d.client.Database("admin").RunCommand(ctx, bson.D{{Key: "dropUser", Value: username}}).Err()
}

// GrantPrivilege implements UserManager. MongoDB's access model is
// role-based, not a per-call GRANT of an arbitrary privilege string like SQL
// — so here `privilege` is deliberately reinterpreted AS the name of a Mongo
// role (e.g. "readWrite", "dbAdmin", "read") to grant on `database` via
// grantRolesToUser. schema/table are ignored: Mongo roles don't scope below
// database level in a way this generic parameter set can express.
func (d *MongoDBDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	return d.client.Database("admin").RunCommand(ctx, bson.D{
		{Key: "grantRolesToUser", Value: username},
		{Key: "roles", Value: bson.A{bson.D{{Key: "role", Value: privilege}, {Key: "db", Value: database}}}},
	}).Err()
}

// RevokePrivilege implements UserManager — see GrantPrivilege for the
// privilege-as-role-name mapping this mirrors via revokeRolesFromUser.
func (d *MongoDBDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	return d.client.Database("admin").RunCommand(ctx, bson.D{
		{Key: "revokeRolesFromUser", Value: username},
		{Key: "roles", Value: bson.A{bson.D{{Key: "role", Value: privilege}, {Key: "db", Value: database}}}},
	}).Err()
}

func (d *MongoDBDriver) Close() error {
	return d.client.Disconnect(context.Background())
}

func splitMongoKey(key string) (collection, docID string, err error) {
	parts := strings.SplitN(key, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("mongodb: clave inválida %q, se espera \"coleccion/idDocumento\"", key)
	}
	return parts[0], parts[1], nil
}

// mongoIDFilter accepts either a 24-char ObjectID hex string or a raw
// string _id, matching how idToString renders both back for display.
func mongoIDFilter(docID string) (bson.M, error) {
	if oid, err := bson.ObjectIDFromHex(docID); err == nil {
		return bson.M{"_id": oid}, nil
	}
	return bson.M{"_id": docID}, nil
}

func idToString(v any) string {
	if oid, ok := v.(bson.ObjectID); ok {
		return oid.Hex()
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}
