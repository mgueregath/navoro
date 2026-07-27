package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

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

// CreateDatabase/DropDatabase are unsupported: a SQLiteDriver is bound to a
// single fixed database file per connection (see ListDatabases above) —
// there's no server-level concept to create/drop another one against.
func (d *SQLiteDriver) CreateDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

func (d *SQLiteDriver) DropDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

// CreateSchema/DropSchema are unsupported: SQLite's only schema is the fixed
// "main" (see ListSchemas above), nothing to create/drop.
func (d *SQLiteDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *SQLiteDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *SQLiteDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCreateTableSQL(quoteIdent(table), columns, quoteIdent)
	if err != nil {
		return err
	}
	_, err = d.db.ExecContext(ctx, stmt)
	return err
}

func (d *SQLiteDriver) DropTable(ctx context.Context, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "DROP TABLE "+quoteIdent(table))
	return err
}

func (d *SQLiteDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := quoteIdent(table)
	createStmt, err := buildCreateTableSQL(ref, colDefs, quoteIdent)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(createStmt)
	sb.WriteString(";\n\n")

	result := d.Query(ctx, database, "SELECT * FROM "+ref)
	if result.Error != "" {
		return "", fmt.Errorf("%s", result.Error)
	}
	colNames := make([]string, len(cols))
	for i, c := range cols {
		colNames[i] = quoteIdent(c.Name)
	}
	for _, row := range result.Rows {
		vals := make([]string, len(row))
		for i, v := range row {
			vals[i] = sqlStringLiteral(v)
		}
		sb.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);\n", ref, strings.Join(colNames, ", "), strings.Join(vals, ", ")))
	}
	return sb.String(), nil
}

func (d *SQLiteDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: false, DropDatabase: false,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer via EXPLAIN QUERY PLAN. SQLite has no
// "actually run it and report real timings" plan variant the way Postgres/
// MySQL EXPLAIN ANALYZE do, so analyze is ignored — EXPLAIN QUERY PLAN is
// always a static plan.
func (d *SQLiteDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	result := d.Query(ctx, database, "EXPLAIN QUERY PLAN "+query)
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// Stats implements StatsProvider with cheap file-based/PRAGMA metrics —
// SQLite has no server process to report connection counts or hit ratios
// for, so this stays to what a single local file can meaningfully expose.
func (d *SQLiteDriver) Stats(ctx context.Context) (EngineStats, error) {
	metrics := []StatMetric{}

	if info, err := os.Stat(d.path); err == nil {
		metrics = append(metrics, StatMetric{Label: "Tamaño del archivo", Value: float64(info.Size()) / (1024 * 1024), Unit: "MB"})
	}

	var pageCount, pageSize, cacheSize int64
	_ = d.db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount)
	_ = d.db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize)
	_ = d.db.QueryRowContext(ctx, "PRAGMA cache_size").Scan(&cacheSize)

	metrics = append(metrics,
		StatMetric{Label: "Páginas", Value: float64(pageCount), Unit: "count"},
		StatMetric{Label: "Tamaño de página", Value: float64(pageSize), Unit: "bytes"},
		StatMetric{Label: "Cache size", Value: float64(cacheSize), Unit: "pages"},
	)

	return EngineStats{Metrics: metrics}, nil
}

// SessionManager/UserManager are deliberately NOT implemented: SQLite is a
// single local file with no concurrent server sessions and no user/
// permission system to model.

func (d *SQLiteDriver) Close() error {
	return d.db.Close()
}
