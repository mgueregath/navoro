package dbexplorer

import (
	"context"
	"fmt"

)

// ListDatabases returns available databases over the SSH-tunneled connection.
func (m *Manager) ListDatabases(connID string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	switch conn.DbType {
	case "postgresql":
		return conn.firstColumn("postgres",
			"SELECT datname FROM pg_database WHERE datistemplate=false ORDER BY datname")
	case "mysql":
		return conn.firstColumn("", "SHOW DATABASES")
	case "sqlite":
		return []string{conn.sqliteRemotePath}, nil
	}
	return nil, fmt.Errorf("unsupported")
}

// ListSchemas returns schemas for a given database.
func (m *Manager) ListSchemas(connID, database string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	switch conn.DbType {
	case "postgresql":
		return conn.firstColumn(database,
			`SELECT schema_name FROM information_schema.schemata
			 WHERE schema_name NOT IN ('pg_catalog','information_schema','pg_toast')
			   AND schema_name NOT LIKE 'pg_temp%' AND schema_name NOT LIKE 'pg_toast_temp%'
			 ORDER BY schema_name`)
	case "mysql":
		return []string{database}, nil
	case "sqlite":
		return []string{"main"}, nil
	}
	return nil, fmt.Errorf("unsupported")
}

// ListTables returns tables for a database/schema using parameterized queries.
func (m *Manager) ListTables(connID, database, schema string) ([]string, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	ctx := context.Background()
	switch conn.DbType {
	case "postgresql":
		if schema == "" {
			schema = "public"
		}
		pool, err := conn.pgGetPool(database)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx,
			`SELECT table_name FROM information_schema.tables
			 WHERE table_schema=$1 AND table_type='BASE TABLE'
			 ORDER BY table_name`, schema)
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
	case "mysql":
		return conn.firstColumn(database, "SHOW TABLES")
	case "sqlite":
		return conn.firstColumn(database, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	}
	return nil, fmt.Errorf("unsupported")
}

// GetColumns returns column metadata using parameterized queries.
func (m *Manager) GetColumns(connID, database, schema, table string) ([]QueryColumn, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	ctx := context.Background()
	switch conn.DbType {
	case "postgresql":
		if schema == "" {
			schema = "public"
		}
		pool, err := conn.pgGetPool(database)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT c.column_name, c.data_type,
			       c.is_nullable='YES',
			       COALESCE(c.column_default,''),
			       CASE WHEN pk.column_name IS NOT NULL THEN 'PK' ELSE '' END
			FROM information_schema.columns c
			LEFT JOIN (
			    SELECT kcu.column_name
			    FROM information_schema.table_constraints tc
			    JOIN information_schema.key_column_usage kcu
			      ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema
			    WHERE tc.constraint_type='PRIMARY KEY'
			      AND tc.table_schema=$1 AND tc.table_name=$2
			) pk ON c.column_name=pk.column_name
			WHERE c.table_schema=$1 AND c.table_name=$2
			ORDER BY c.ordinal_position`, schema, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var cols []QueryColumn
		for rows.Next() {
			var c QueryColumn
			rows.Scan(&c.Name, &c.DataType, &c.Nullable, &c.Default, &c.Key)
			cols = append(cols, c)
		}
		return cols, rows.Err()

	case "mysql":
		db, err := conn.myGetDB(database)
		if err != nil {
			return nil, err
		}
		rows, err := db.QueryContext(ctx, `
			SELECT COLUMN_NAME, DATA_TYPE,
			       IF(IS_NULLABLE='YES','1','0'),
			       COALESCE(COLUMN_DEFAULT,''),
			       COLUMN_KEY
			FROM INFORMATION_SCHEMA.COLUMNS
			WHERE TABLE_SCHEMA=? AND TABLE_NAME=?
			ORDER BY ORDINAL_POSITION`, database, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var cols []QueryColumn
		for rows.Next() {
			var c QueryColumn
			var nullableStr string
			rows.Scan(&c.Name, &c.DataType, &nullableStr, &c.Default, &c.Key)
			c.Nullable = nullableStr == "1"
			cols = append(cols, c)
		}
		return cols, rows.Err()
	case "sqlite":
		rows, err := conn.sqliteDB.QueryContext(ctx, `SELECT name, type, [notnull] = 0, COALESCE(dflt_value,''), CASE WHEN pk > 0 THEN 'PK' ELSE '' END FROM pragma_table_info(?) ORDER BY cid`, table)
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
	return nil, fmt.Errorf("unsupported")
}

// GetIndexes returns index metadata for a table, grouped by index name.
func (m *Manager) GetIndexes(connID, database, schema, table string) ([]Index, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	ctx := context.Background()
	switch conn.DbType {
	case "postgresql":
		if schema == "" {
			schema = "public"
		}
		pool, err := conn.pgGetPool(database)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT i.relname, a.attname, ix.indisunique
			FROM pg_class t
			JOIN pg_index ix ON t.oid = ix.indrelid
			JOIN pg_class i ON i.oid = ix.indexrelid
			JOIN pg_namespace n ON n.oid = t.relnamespace
			JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = ANY(ix.indkey)
			WHERE t.relname = $2 AND n.nspname = $1
			ORDER BY i.relname, array_position(ix.indkey, a.attnum)`, schema, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		byName := map[string]*Index{}
		var order []string
		for rows.Next() {
			var name, col string
			var unique bool
			if err := rows.Scan(&name, &col, &unique); err != nil {
				return nil, err
			}
			idx, ok := byName[name]
			if !ok {
				idx = &Index{Name: name, Unique: unique}
				byName[name] = idx
				order = append(order, name)
			}
			idx.Columns = append(idx.Columns, col)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out := make([]Index, len(order))
		for i, n := range order {
			out[i] = *byName[n]
		}
		return out, nil

	case "mysql":
		db, err := conn.myGetDB(database)
		if err != nil {
			return nil, err
		}
		rows, err := db.QueryContext(ctx, `
			SELECT INDEX_NAME, COLUMN_NAME, NON_UNIQUE
			FROM INFORMATION_SCHEMA.STATISTICS
			WHERE TABLE_SCHEMA=? AND TABLE_NAME=?
			ORDER BY INDEX_NAME, SEQ_IN_INDEX`, database, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		byName := map[string]*Index{}
		var order []string
		for rows.Next() {
			var name, col string
			var nonUnique int
			if err := rows.Scan(&name, &col, &nonUnique); err != nil {
				return nil, err
			}
			idx, ok := byName[name]
			if !ok {
				idx = &Index{Name: name, Unique: nonUnique == 0}
				byName[name] = idx
				order = append(order, name)
			}
			idx.Columns = append(idx.Columns, col)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out := make([]Index, len(order))
		for i, n := range order {
			out[i] = *byName[n]
		}
		return out, nil

	case "sqlite":
		rows, err := conn.sqliteDB.QueryContext(ctx, `
			SELECT il."name", ii."name", il."unique"
			FROM pragma_index_list(?) il, pragma_index_info(il."name") ii
			ORDER BY il."name", ii.seqno`, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		byName := map[string]*Index{}
		var order []string
		for rows.Next() {
			var name, col string
			var unique bool
			if err := rows.Scan(&name, &col, &unique); err != nil {
				return nil, err
			}
			idx, ok := byName[name]
			if !ok {
				idx = &Index{Name: name, Unique: unique}
				byName[name] = idx
				order = append(order, name)
			}
			idx.Columns = append(idx.Columns, col)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out := make([]Index, len(order))
		for i, n := range order {
			out[i] = *byName[n]
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported")
}

// GetForeignKeys returns foreign key columns for a table.
func (m *Manager) GetForeignKeys(connID, database, schema, table string) ([]ForeignKey, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	ctx := context.Background()
	switch conn.DbType {
	case "postgresql":
		if schema == "" {
			schema = "public"
		}
		pool, err := conn.pgGetPool(database)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT tc.constraint_name, kcu.column_name, ccu.table_name, ccu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			JOIN information_schema.constraint_column_usage ccu
			  ON tc.constraint_name = ccu.constraint_name AND tc.table_schema = ccu.table_schema
			WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = $1 AND tc.table_name = $2`,
			schema, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []ForeignKey
		for rows.Next() {
			var fk ForeignKey
			if err := rows.Scan(&fk.Name, &fk.Column, &fk.RefTable, &fk.RefColumn); err != nil {
				return nil, err
			}
			out = append(out, fk)
		}
		return out, rows.Err()

	case "mysql":
		db, err := conn.myGetDB(database)
		if err != nil {
			return nil, err
		}
		rows, err := db.QueryContext(ctx, `
			SELECT CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
			FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
			WHERE TABLE_SCHEMA=? AND TABLE_NAME=? AND REFERENCED_TABLE_NAME IS NOT NULL`,
			database, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []ForeignKey
		for rows.Next() {
			var fk ForeignKey
			if err := rows.Scan(&fk.Name, &fk.Column, &fk.RefTable, &fk.RefColumn); err != nil {
				return nil, err
			}
			out = append(out, fk)
		}
		return out, rows.Err()

	case "sqlite":
		rows, err := conn.sqliteDB.QueryContext(ctx, `
			SELECT 'fk_' || "id", "from", "table", "to" FROM pragma_foreign_key_list(?)`, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []ForeignKey
		for rows.Next() {
			var fk ForeignKey
			if err := rows.Scan(&fk.Name, &fk.Column, &fk.RefTable, &fk.RefColumn); err != nil {
				return nil, err
			}
			out = append(out, fk)
		}
		return out, rows.Err()
	}
	return nil, fmt.Errorf("unsupported")
}

// Query executes arbitrary SQL and returns the result.
func (m *Manager) Query(connID, database, query string) (QueryResult, error) {
	conn := m.get(connID)
	if conn == nil {
		return QueryResult{Error: "connection not found"}, nil
	}
	return conn.execQuery(database, query), nil
}
