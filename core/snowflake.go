package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	sf "github.com/snowflakedb/gosnowflake"
)

func init() {
	RegisterDriver("snowflake", newSnowflakeDriver)
}

// SnowflakeDriver implements Driver for Snowflake. Snowflake is a cloud
// data warehouse reached over HTTPS by account identifier, not host:port —
// ConnParams.Host is repurposed as the account identifier, and
// ConnParams.Database as the initial database. It's always accessed
// directly over the internet (never via an on-prem SSH tunnel), so
// ConnParams.Dial is not supported/used here.
type SnowflakeDriver struct {
	db *sql.DB
}

func newSnowflakeDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	dsn, err := sf.DSN(&sf.Config{
		Account:  params.Host,
		User:     params.User,
		Password: params.Password,
		Database: params.Database,
	})
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("snowflake", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &SnowflakeDriver{db: db}, nil
}

func (d *SnowflakeDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return firstColumn(d.Query(ctx, "", "SELECT database_name FROM information_schema.databases ORDER BY database_name"))
}

func (d *SnowflakeDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT schema_name FROM information_schema.schemata WHERE catalog_name = ? ORDER BY schema_name`, database)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *SnowflakeDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_catalog = ? AND table_schema = ? AND table_type = 'BASE TABLE'
		 ORDER BY table_name`, database, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *SnowflakeDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT c.column_name, c.data_type,
		       CASE WHEN c.is_nullable='YES' THEN 1 ELSE 0 END,
		       COALESCE(c.column_default,''),
		       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM information_schema.columns c
		LEFT JOIN (
		    SELECT kcu.column_name
		    FROM information_schema.table_constraints tc
		    JOIN information_schema.key_column_usage kcu
		      ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema
		    WHERE tc.constraint_type='PRIMARY KEY'
		      AND tc.table_catalog=? AND tc.table_schema=? AND tc.table_name=?
		) pk ON pk.column_name = c.column_name
		WHERE c.table_catalog=? AND c.table_schema=? AND c.table_name=?
		ORDER BY c.ordinal_position`, database, schema, table, database, schema, table)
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

func (d *SnowflakeDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	// Snowflake has no traditional secondary indexes (it uses automatic
	// micro-partition pruning instead) — nothing meaningful to list.
	return nil, nil
}

func (d *SnowflakeDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT fk.constraint_name, fk.column_name, pk.table_name, pk.column_name
		FROM information_schema.key_column_usage fk
		JOIN information_schema.referential_constraints rc
		  ON rc.constraint_name = fk.constraint_name AND rc.constraint_schema = fk.table_schema
		JOIN information_schema.key_column_usage pk
		  ON pk.constraint_name = rc.unique_constraint_name AND pk.constraint_schema = rc.unique_constraint_schema
		WHERE fk.table_catalog = ? AND fk.table_schema = ? AND fk.table_name = ?`,
		database, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *SnowflakeDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

func (d *SnowflakeDriver) CreateDatabase(ctx context.Context, name string) error {
	_, err := d.db.ExecContext(ctx, "CREATE DATABASE "+quoteIdent(name))
	return err
}

func (d *SnowflakeDriver) DropDatabase(ctx context.Context, name string) error {
	_, err := d.db.ExecContext(ctx, "DROP DATABASE "+quoteIdent(name))
	return err
}

func (d *SnowflakeDriver) CreateSchema(ctx context.Context, database, schema string) error {
	_, err := d.db.ExecContext(ctx, "CREATE SCHEMA "+quoteIdent(database)+"."+quoteIdent(schema))
	return err
}

func (d *SnowflakeDriver) DropSchema(ctx context.Context, database, schema string) error {
	_, err := d.db.ExecContext(ctx, "DROP SCHEMA "+quoteIdent(database)+"."+quoteIdent(schema))
	return err
}

func (d *SnowflakeDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCreateTableSQL(quoteIdent(database)+"."+quoteIdent(schema)+"."+quoteIdent(table), columns, quoteIdent)
	if err != nil {
		return err
	}
	_, err = d.db.ExecContext(ctx, stmt)
	return err
}

func (d *SnowflakeDriver) DropTable(ctx context.Context, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "DROP TABLE "+quoteIdent(database)+"."+quoteIdent(schema)+"."+quoteIdent(table))
	return err
}

func (d *SnowflakeDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
	cols, err := d.GetColumns(ctx, database, schema, table)
	if err != nil {
		return "", err
	}
	colDefs := make([]ColumnDef, len(cols))
	for i, c := range cols {
		colDefs[i] = ColumnDef{Name: c.Name, Type: c.DataType, Nullable: c.Nullable, PrimaryKey: c.Key == "PK", Default: c.Default}
	}
	ref := quoteIdent(database) + "." + quoteIdent(schema) + "." + quoteIdent(table)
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

func (d *SnowflakeDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: true, DropDatabase: true,
		CreateSchema: true, DropSchema: true,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explain implements Explainer via EXPLAIN USING TEXT. Snowflake has no
// single-statement "run it for real and report actual timings" analog —
// that requires pulling QUERY_HISTORY/QUERY_PROFILE after the fact — so
// analyze is ignored and the static text plan is always returned.
func (d *SnowflakeDriver) Explain(ctx context.Context, database, query string, analyze bool) (QueryResult, error) {
	result := d.Query(ctx, database, "EXPLAIN USING TEXT "+query)
	if result.Error != "" {
		return QueryResult{}, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

// StatsProvider and SessionManager are deliberately NOT implemented:
// Snowflake's activity/session views live in ACCOUNT_USAGE/INFORMATION_
// SCHEMA.QUERY_HISTORY and typically require elevated grants (ACCOUNTADMIN
// or a monitoring role) most connections used through navoro won't have —
// rather than defensively code around privilege errors that may or may not
// occur, these are skipped entirely.

// ListUsers implements UserManager via SHOW USERS.
func (d *SnowflakeDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := d.db.QueryContext(ctx, "SHOW USERS")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	nameIdx, disabledIdx, ownerIdx := -1, -1, -1
	for i, c := range cols {
		switch strings.ToLower(c) {
		case "name":
			nameIdx = i
		case "disabled":
			disabledIdx = i
		case "owner":
			ownerIdx = i
		}
	}
	var out []UserInfo
	raw := make([]sql.RawBytes, len(cols))
	dest := make([]interface{}, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		u := UserInfo{}
		if nameIdx >= 0 {
			u.Name = string(raw[nameIdx])
		}
		if ownerIdx >= 0 && string(raw[ownerIdx]) != "" {
			u.Roles = []string{string(raw[ownerIdx])}
		}
		if disabledIdx >= 0 {
			u.Superuser = strings.EqualFold(string(raw[disabledIdx]), "false")
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUser implements UserManager.
func (d *SnowflakeDriver) CreateUser(ctx context.Context, username, password string) error {
	_, err := d.db.ExecContext(ctx, "CREATE USER "+quoteIdent(username)+" PASSWORD = "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager.
func (d *SnowflakeDriver) DropUser(ctx context.Context, username string) error {
	_, err := d.db.ExecContext(ctx, "DROP USER "+quoteIdent(username))
	return err
}

// snowflakePrivilegeScope renders the ON-clause target for a GRANT/REVOKE.
func snowflakePrivilegeScope(database, schema, table string) string {
	switch {
	case table != "":
		return "TABLE " + quoteIdent(database) + "." + quoteIdent(schema) + "." + quoteIdent(table)
	case schema != "":
		return "SCHEMA " + quoteIdent(database) + "." + quoteIdent(schema)
	default:
		return "DATABASE " + quoteIdent(database)
	}
}

// GrantPrivilege implements UserManager.
func (d *SnowflakeDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "GRANT "+privilege+" ON "+snowflakePrivilegeScope(database, schema, table)+" TO USER "+quoteIdent(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *SnowflakeDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "REVOKE "+privilege+" ON "+snowflakePrivilegeScope(database, schema, table)+" FROM USER "+quoteIdent(username))
	return err
}

func (d *SnowflakeDriver) Close() error {
	return d.db.Close()
}
