package dbexplorer

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// execSQL runs query against any database/sql.DB (MySQL, SQLite) and formats
// the result generically — a SELECT returns rows/columns, anything else
// (DML/DDL) falls back to Exec and reports rows affected.
func execSQL(ctx context.Context, db *sql.DB, query string) QueryResult {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		result, execErr := db.ExecContext(ctx, query)
		if execErr != nil {
			return QueryResult{Error: execErr.Error()}
		}
		affected, _ := result.RowsAffected()
		return QueryResult{RowCount: int(affected)}
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{Error: err.Error()}
	}
	var res QueryResult
	res.Columns = cols

	raw := make([]sql.RawBytes, len(cols))
	dest := make([]interface{}, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			break
		}
		row := make([]string, len(cols))
		for i, v := range raw {
			if v == nil {
				row[i] = ""
			} else {
				row[i] = string(v)
			}
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{Error: err.Error()}
	}
	res.RowCount = len(res.Rows)
	return res
}

// scannableRows is satisfied by both *pgx.Rows and *sql.Rows, letting
// scanIndexes/scanForeignKeys be shared across drivers.
type scannableRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

// scanIndexes reads (indexName, columnName, unique) triples and groups them
// by index, preserving first-seen order.
func scanIndexes(rows scannableRows) ([]Index, error) {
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

// scanForeignKeys reads (name, column, refTable, refColumn) rows directly
// into ForeignKey values.
func scanForeignKeys(rows scannableRows) ([]ForeignKey, error) {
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

// firstColumn extracts the first column of every row from a QueryResult,
// for drivers whose "list X" queries are single-column (SHOW DATABASES etc).
func firstColumn(r QueryResult) ([]string, error) {
	if r.Error != "" {
		return nil, fmt.Errorf("%s", r.Error)
	}
	var out []string
	for _, row := range r.Rows {
		if len(row) > 0 {
			out = append(out, row[0])
		}
	}
	return out, nil
}

// toString formats an arbitrary driver-returned value (Cassandra/Mongo/ES
// results all arrive as interface{} rather than database/sql's typed Scan)
// into the plain string QueryResult expects.
func toString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339)
	case fmt.Stringer:
		return t.String()
	default:
		return fmt.Sprintf("%v", t)
	}
}
