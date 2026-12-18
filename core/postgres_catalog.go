package dbexplorer

import (
	"context"
	"encoding/json"
	"fmt"
)

// PostgresCatalog returns one snapshot per database, including empty schemas.
// Use the same visibility filters as ListSchemas and ListTables. Aggregate
// each kind separately so multicolumn indexes and foreign keys don't multiply
// the column rows.
func (m *Manager) PostgresCatalog(ctx context.Context, connID, database string) (json.RawMessage, error) {
	conn := m.get(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	driver, ok := conn.driver.(*PostgresDriver)
	if !ok {
		return nil, fmt.Errorf("catalog requires PostgreSQL")
	}
	pool, err := driver.pool(ctx, database)
	if err != nil {
		return nil, err
	}
	var catalog json.RawMessage
	err = pool.QueryRow(ctx, postgresCatalogSQL).Scan(&catalog)
	return catalog, err
}

const postgresCatalogSQL = `
WITH schemas AS (
    SELECT schema_name FROM information_schema.schemata
    WHERE schema_name NOT IN ('pg_catalog','information_schema','pg_toast')
      AND schema_name NOT LIKE 'pg_temp%' AND schema_name NOT LIKE 'pg_toast_temp%'
), visible AS (
    SELECT t.table_schema, t.table_name, r.oid
    FROM information_schema.tables t
    JOIN schemas s ON s.schema_name = t.table_schema
    JOIN pg_namespace n ON n.nspname = t.table_schema
    JOIN pg_class r ON r.relnamespace = n.oid AND r.relname = t.table_name
    WHERE t.table_type = 'BASE TABLE'
), cols AS (
    SELECT v.oid, json_agg(json_build_object(
        'name', c.column_name, 'dataType', c.data_type, 'nullable', c.is_nullable = 'YES',
        'default', coalesce(c.column_default, ''),
        'key', CASE WHEN c.ordinal_position = ANY(pk.conkey) THEN 'PK' ELSE '' END
    ) ORDER BY c.ordinal_position) AS items
    FROM visible v
    JOIN information_schema.columns c ON c.table_schema = v.table_schema AND c.table_name = v.table_name
    LEFT JOIN pg_constraint pk ON pk.conrelid = v.oid AND pk.contype = 'p'
    GROUP BY v.oid
), idx AS (
    SELECT v.oid, i.relname, x.indisunique, array_agg(a.attname ORDER BY k.pos) AS names
    FROM visible v
    JOIN pg_index x ON x.indrelid = v.oid
    JOIN pg_class i ON i.oid = x.indexrelid
    CROSS JOIN LATERAL unnest(x.indkey) WITH ORDINALITY k(num, pos)
    JOIN pg_attribute a ON a.attrelid = v.oid AND a.attnum = k.num
    GROUP BY v.oid, i.relname, x.indisunique
), indexes AS (
    SELECT oid, json_agg(json_build_object(
        'name', relname, 'columns', names, 'unique', indisunique
    ) ORDER BY relname) AS items FROM idx GROUP BY oid
), fks AS (
    SELECT v.oid, json_agg(json_build_object(
        'name', f.conname, 'column', a.attname, 'refTable', r.relname, 'refColumn', b.attname
    ) ORDER BY f.conname, k.pos) AS items
    FROM visible v
    JOIN pg_constraint f ON f.conrelid = v.oid AND f.contype = 'f'
    JOIN pg_class r ON r.oid = f.confrelid
    CROSS JOIN LATERAL unnest(f.conkey, f.confkey) WITH ORDINALITY k(src, dst, pos)
    JOIN pg_attribute a ON a.attrelid = v.oid AND a.attnum = k.src
    JOIN pg_attribute b ON b.attrelid = r.oid AND b.attnum = k.dst
    GROUP BY v.oid
), tables AS (
    SELECT v.table_schema, json_object_agg(v.table_name, json_build_object(
        'columns', coalesce(c.items, '[]'), 'indexes', coalesce(i.items, '[]'),
        'foreignkeys', coalesce(f.items, '[]')
    ) ORDER BY v.table_name) AS items
    FROM visible v LEFT JOIN cols c USING (oid)
    LEFT JOIN indexes i USING (oid) LEFT JOIN fks f USING (oid)
    GROUP BY v.table_schema
)
SELECT coalesce(json_object_agg(s.schema_name, coalesce(t.items, '{}') ORDER BY s.schema_name), '{}')
FROM schemas s LEFT JOIN tables t ON s.schema_name = t.table_schema`
