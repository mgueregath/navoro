package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	_ "github.com/nakagami/firebirdsql"
)

func init() {
	RegisterDriver("firebird", newFirebirdDriver)
}

// FirebirdDriver implements Driver for Firebird. Like Oracle, one
// connection is scoped to a single database file (ConnParams.Database) —
// there's no cross-database catalog to browse, and Firebird has no schema
// concept either, so ListDatabases/ListSchemas both just echo back the
// fixed value, same pattern as SQLite.
//
// Note: firebirdsql has no public custom-dialer hook, so SSH-tunneled
// connections aren't supported for Firebird yet — only ConnectDirect.
type FirebirdDriver struct {
	db       *sql.DB
	database string
}

func newFirebirdDriver(ctx context.Context, id string, params ConnParams) (Driver, error) {
	host := params.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := params.Port
	if port == 0 {
		port = 3050
	}
	dsn := fmt.Sprintf("%s:%s@%s:%d/%s",
		url.QueryEscape(params.User), url.QueryEscape(params.Password), host, port, url.PathEscape(params.Database))
	db, err := sql.Open("firebirdsql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &FirebirdDriver{db: db, database: params.Database}, nil
}

func (d *FirebirdDriver) ListDatabases(ctx context.Context) ([]string, error) {
	return []string{d.database}, nil
}

func (d *FirebirdDriver) ListSchemas(ctx context.Context, database string) ([]string, error) {
	return []string{"main"}, nil
}

func (d *FirebirdDriver) ListTables(ctx context.Context, database, schema string) ([]string, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT TRIM(rdb$relation_name) FROM rdb$relations
		 WHERE rdb$view_blr IS NULL AND (rdb$system_flag IS NULL OR rdb$system_flag = 0)
		 ORDER BY rdb$relation_name`)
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

func (d *FirebirdDriver) GetColumns(ctx context.Context, database, schema, table string) ([]QueryColumn, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT TRIM(rf.rdb$field_name), COALESCE(TRIM(t.rdb$type_name), 'UNKNOWN'),
		       CASE WHEN rf.rdb$null_flag IS NULL THEN 1 ELSE 0 END,
		       COALESCE(TRIM(rf.rdb$default_source), ''),
		       CASE WHEN pk.rdb$field_name IS NOT NULL THEN 'PK' ELSE '' END
		FROM rdb$relation_fields rf
		JOIN rdb$fields f ON f.rdb$field_name = rf.rdb$field_source
		LEFT JOIN rdb$types t ON t.rdb$field_name = 'RDB$FIELD_TYPE' AND t.rdb$type = f.rdb$field_type
		LEFT JOIN (
		    SELECT s.rdb$field_name
		    FROM rdb$relation_constraints rc
		    JOIN rdb$index_segments s ON s.rdb$index_name = rc.rdb$index_name
		    WHERE rc.rdb$constraint_type = 'PRIMARY KEY' AND rc.rdb$relation_name = ?
		) pk ON pk.rdb$field_name = rf.rdb$field_name
		WHERE rf.rdb$relation_name = ?
		ORDER BY rf.rdb$field_position`, table, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []QueryColumn
	for rows.Next() {
		var c QueryColumn
		var nullable int
		if err := rows.Scan(&c.Name, &c.DataType, &nullable, &c.Default, &c.Key); err != nil {
			return nil, err
		}
		c.Nullable = nullable == 1
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d *FirebirdDriver) GetIndexes(ctx context.Context, database, schema, table string) ([]Index, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT TRIM(i.rdb$index_name), TRIM(s.rdb$field_name), CASE WHEN i.rdb$unique_flag = 1 THEN 1 ELSE 0 END
		FROM rdb$indices i
		JOIN rdb$index_segments s ON s.rdb$index_name = i.rdb$index_name
		WHERE i.rdb$relation_name = ?
		ORDER BY i.rdb$index_name, s.rdb$field_position`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string]*Index{}
	var order []string
	for rows.Next() {
		var name, col string
		var unique int
		if err := rows.Scan(&name, &col, &unique); err != nil {
			return nil, err
		}
		idx, ok := byName[name]
		if !ok {
			idx = &Index{Name: name, Unique: unique == 1}
			byName[name] = idx
			order = append(order, name)
		}
		idx.Columns = append(idx.Columns, col)
	}
	out := make([]Index, len(order))
	for i, n := range order {
		out[i] = *byName[n]
	}
	return out, rows.Err()
}

func (d *FirebirdDriver) GetForeignKeys(ctx context.Context, database, schema, table string) ([]ForeignKey, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT TRIM(rc.rdb$constraint_name), TRIM(s.rdb$field_name),
		       TRIM(rc2.rdb$relation_name), TRIM(s2.rdb$field_name)
		FROM rdb$relation_constraints rc
		JOIN rdb$ref_constraints refc ON refc.rdb$constraint_name = rc.rdb$constraint_name
		JOIN rdb$relation_constraints rc2 ON rc2.rdb$constraint_name = refc.rdb$const_name_uq
		JOIN rdb$index_segments s ON s.rdb$index_name = rc.rdb$index_name
		JOIN rdb$index_segments s2 ON s2.rdb$index_name = rc2.rdb$index_name AND s2.rdb$field_position = s.rdb$field_position
		WHERE rc.rdb$constraint_type = 'FOREIGN KEY' AND rc.rdb$relation_name = ?`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForeignKeys(rows)
}

func (d *FirebirdDriver) Query(ctx context.Context, database, query string) QueryResult {
	return execSQL(ctx, d.db, query)
}

// CreateDatabase/DropDatabase are unsupported: a connection is scoped to a
// single fixed database file (ConnParams.Database, see ListDatabases above).
func (d *FirebirdDriver) CreateDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

func (d *FirebirdDriver) DropDatabase(ctx context.Context, name string) error {
	return ErrUnsupported
}

// CreateSchema/DropSchema are unsupported: Firebird has no schema concept
// (see ListSchemas above, which always returns the fixed "main").
func (d *FirebirdDriver) CreateSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *FirebirdDriver) DropSchema(ctx context.Context, database, schema string) error {
	return ErrUnsupported
}

func (d *FirebirdDriver) CreateTable(ctx context.Context, database, schema, table string, columns []ColumnDef) error {
	stmt, err := buildCreateTableSQL(quoteIdent(table), columns, quoteIdent)
	if err != nil {
		return err
	}
	_, err = d.db.ExecContext(ctx, stmt)
	return err
}

func (d *FirebirdDriver) DropTable(ctx context.Context, database, schema, table string) error {
	_, err := d.db.ExecContext(ctx, "DROP TABLE "+quoteIdent(table))
	return err
}

func (d *FirebirdDriver) BackupTable(ctx context.Context, database, schema, table string) (string, error) {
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

func (d *FirebirdDriver) Capabilities() Capabilities {
	return Capabilities{
		CreateDatabase: false, DropDatabase: false,
		CreateSchema: false, DropSchema: false,
		CreateTable: true, DropTable: true,
		Backup: true, Restore: true,
	}
}

// Explainer is deliberately NOT implemented: classic Firebird has no
// single-statement "EXPLAIN <query>" SQL surface — plan info is normally
// obtained through isql's SET PLAN/client-side API hooks, not through a
// query text this driver's Query() path could run, so forcing something
// here would be fragile.

// SessionManager is deliberately NOT implemented for the same reason no
// StatsProvider is added: Firebird's per-connection SQL surface has no
// lightweight equivalent of a process/session list (that lives in the
// gstat/gfix tooling instead of SQL), so there's nothing solid to build on.

// ListUsers implements UserManager via SEC$USERS (Firebird 3+ only — older
// Firebird has no SQL-visible user table at all).
func (d *FirebirdDriver) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT TRIM(sec$user_name), COALESCE(sec$admin, 'FALSE') FROM sec$users ORDER BY sec$user_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserInfo
	for rows.Next() {
		var name, admin string
		if err := rows.Scan(&name, &admin); err != nil {
			return nil, err
		}
		out = append(out, UserInfo{Name: name, Superuser: strings.EqualFold(admin, "TRUE")})
	}
	return out, rows.Err()
}

// CreateUser implements UserManager (Firebird 3+).
func (d *FirebirdDriver) CreateUser(ctx context.Context, username, password string) error {
	_, err := d.db.ExecContext(ctx, "CREATE USER "+quoteIdent(username)+" PASSWORD "+sqlStringLiteral(password))
	return err
}

// DropUser implements UserManager (Firebird 3+).
func (d *FirebirdDriver) DropUser(ctx context.Context, username string) error {
	_, err := d.db.ExecContext(ctx, "DROP USER "+quoteIdent(username))
	return err
}

// GrantPrivilege implements UserManager (database/schema are ignored —
// a Firebird connection is scoped to one fixed database file with no
// schema level, see ListDatabases/ListSchemas above; table is the only
// scope that varies here, with an empty table meaning a database-wide grant).
func (d *FirebirdDriver) GrantPrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	scope := "ON " + quoteIdent(table) + " "
	if table == "" {
		scope = ""
	}
	_, err := d.db.ExecContext(ctx, "GRANT "+privilege+" "+scope+"TO "+quoteIdent(username))
	return err
}

// RevokePrivilege implements UserManager.
func (d *FirebirdDriver) RevokePrivilege(ctx context.Context, username, privilege, database, schema, table string) error {
	scope := "ON " + quoteIdent(table) + " "
	if table == "" {
		scope = ""
	}
	_, err := d.db.ExecContext(ctx, "REVOKE "+privilege+" "+scope+"FROM "+quoteIdent(username))
	return err
}

func (d *FirebirdDriver) Close() error {
	return d.db.Close()
}
