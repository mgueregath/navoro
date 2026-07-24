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
