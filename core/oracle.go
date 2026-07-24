package dbexplorer

import (
	"context"
	"database/sql"

	go_ora "github.com/sijms/go-ora/v2"
)

func init() {
	RegisterDriver("oracle", newOracleDriver)
}

// OracleDriver implements Driver for Oracle Database.
//
// Oracle has no "list of databases" concept the way Postgres/MySQL do — one
// connection is always scoped to a single service (ConnParams.Database).
// What other engines call a "schema" maps to an Oracle user/owner, so
// ListSchemas here returns real Oracle schemas (all_users) rather than a
// single fixed value — same "collapse when there's only one" sidebar rule
// as SQL Server applies naturally.
//
// Note: go-ora has no public custom-dialer hook (unlike pgx/go-mssqldb/
// go-redis), so SSH-tunneled connections aren't supported for Oracle yet —
// only ConnectDirect. Connect (tunneled) will fail at dial time if attempted.
type OracleDriver struct {
	db *sql.DB
}

func newOracleDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	urlOptions := map[string]string{}
	dsn := go_ora.BuildUrl(params.Host, params.Port, params.Database, params.User, params.Password, urlOptions)
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &OracleDriver{db: db}, nil
}

func (d *OracleDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT ora_database_name FROM dual"))
}

func (d *OracleDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return firstColumn(d.Query(ctx, database,
		`SELECT username FROM all_users ORDER BY username`))
}

func (d *OracleDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT table_name FROM all_tables WHERE owner = :1 ORDER BY table_name`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (d *OracleDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT c.column_name, c.data_type,
		       CASE WHEN c.nullable='Y' THEN 1 ELSE 0 END,
		       COALESCE(c.data_default,''),
		       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM all_tab_columns c
		LEFT JOIN (
		    SELECT acc.column_name
		    FROM all_constraints ac
		    JOIN all_cons_columns acc ON acc.constraint_name = ac.constraint_name AND acc.owner = ac.owner
		    WHERE ac.constraint_type = 'P' AND ac.owner = :1 AND ac.table_name = :2
		) pk ON pk.column_name = c.column_name
		WHERE c.owner = :1 AND c.table_name = :2
		ORDER BY c.column_id`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		var nullable int
		rows.Scan(&c.Name, &c.DataType, &nullable, &c.Default, &c.Key)
		c.Nullable = nullable == 1
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *OracleDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT i.index_name, c.column_name, CASE WHEN i.uniqueness='UNIQUE' THEN 1 ELSE 0 END
		FROM all_indexes i
		JOIN all_ind_columns c ON c.index_name = i.index_name AND c.index_owner = i.owner
		WHERE i.owner = :1 AND i.table_name = :2
		ORDER BY i.index_name, c.column_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIndexes(rows)
}

func (d *OracleDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT ac.constraint_name, acc.column_name, r_acc.table_name, r_acc.column_name
		FROM all_constraints ac
		JOIN all_cons_columns acc ON acc.constraint_name = ac.constraint_name AND acc.owner = ac.owner
		JOIN all_constraints r_ac ON r_ac.constraint_name = ac.r_constraint_name AND r_ac.owner = ac.r_owner
		JOIN all_cons_columns r_acc ON r_acc.constraint_name = r_ac.constraint_name AND r_acc.owner = r_ac.owner
		WHERE ac.constraint_type = 'R' AND ac.owner = :1 AND ac.table_name = :2`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *OracleDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

func (d *OracleDriver) Close() error {
	return d.db.Close()
}
