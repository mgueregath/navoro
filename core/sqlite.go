package dbexplorer

import (
	"context"
	"database/sql"

	_ "modernc.org/sqlite"
)

// SQLiteDriver implements Driver for a local SQLite file. Unlike the
// network engines, SQLite doesn't go through the ConnParams/DialFunc
// registry — it's opened directly from a local path (see manager.go's
// ConnectSQLite/ConnectLocalSQLite, which handle the SFTP download/upload
// for remote files; that transport concern is orthogonal to SQL access and
// deliberately kept out of this driver).
type SQLiteDriver struct {
	db   *sql.DB
	path string
}

// openSQLite opens (and pings) a local SQLite file.
func openSQLite(path string) (*SQLiteDriver, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	_, _ = db.Exec("PRAGMA journal_mode=DELETE")
	return &SQLiteDriver{db: db, path: path}, nil
}

func (d *SQLiteDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return []string{d.path}, nil
}

func (d *SQLiteDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"main"}, nil
}

func (d *SQLiteDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	return firstColumn(d.Query(ctx, database,
		"SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"))
}

func (d *SQLiteDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT name, type, [notnull] = 0, COALESCE(dflt_value,''), CASE WHEN pk > 0 THEN 'PK' ELSE '' END
		 FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		if err := rows.Scan(&c.Name, &c.DataType, &c.Nullable, &c.Default, &c.Key); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *SQLiteDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT il."name", ii."name", il."unique"
		FROM pragma_index_list(?) il, pragma_index_info(il."name") ii
		ORDER BY il."name", ii.seqno`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIndexes(rows)
}

func (d *SQLiteDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT 'fk_' || "id", "from", "table", "to" FROM pragma_foreign_key_list(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *SQLiteDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

func (d *SQLiteDriver) Close() error {
	return d.db.Close()
}
