// Dialect-aware identifier quoting and statement building, shared by the
// editable results grid, CSV import, and backup/restore — all of which
// build SQL/CQL client-side and run it through the existing generic
// api.query endpoint rather than needing dedicated backend support.

const BRACKET_QUOTE = new Set(['sqlserver'])
const BACKTICK_QUOTE = new Set(['mysql', 'mariadb', 'clickhouse'])

export function quoteIdent(dbType, name) {
  if (BRACKET_QUOTE.has(dbType)) return `[${String(name).replace(/]/g, ']]')}]`
  if (BACKTICK_QUOTE.has(dbType)) return `\`${String(name).replace(/`/g, '``')}\``
  return `"${String(name).replace(/"/g, '""')}"`
}

export function qualifiedTable(dbType, schema, table) {
  const t = quoteIdent(dbType, table)
  return schema ? `${quoteIdent(dbType, schema)}.${t}` : t
}

// Every value is sent as a quoted string literal — nearly every SQL engine
// coerces a string literal into the target column's type on assignment
// (numeric, date, boolean columns included), so this stays correct without
// needing per-engine type introspection for every edit.
export function quoteValue(v) {
  if (v === null || v === undefined || v === '') return 'NULL'
  return `'${String(v).replace(/'/g, "''")}'`
}

// Sorting a results grid can't just reorder the rows already in memory —
// the query is capped (LIMIT 100 for tables opened from the tree), so
// client-side sorting would only reorder whatever 100 rows happened to
// come back, not the true top/bottom of the full table. Instead, clicking
// a header rewrites the query's ORDER BY and re-runs it. Not a real SQL
// parser — just enough to handle `SELECT ... [ORDER BY ...] [LIMIT n]`,
// which covers both our own generated queries and most hand-written ones.
const ORDER_BY_RE = /\s+order\s+by\s+[\s\S]+?(?=\s+(?:limit\s+\d+|fetch\s+first\s+\d+\s+rows\s+only)\s*$|$)/i
const LIMIT_RE = /\s+(?:limit\s+\d+|fetch\s+first\s+\d+\s+rows\s+only)\s*$/i

export function stripOrderBy(sql) {
  return sql
    .replace(/;\s*$/, '')
    .replace(ORDER_BY_RE, '')
    .trimEnd()
}

export function applyOrderBy(sql, dbType, column, dir) {
  const base = stripOrderBy(sql)
  const clause = `ORDER BY ${quoteIdent(dbType, column)} ${dir}`
  const limitMatch = base.match(LIMIT_RE)
  if (limitMatch) {
    return `${base.slice(0, limitMatch.index)} ${clause}${limitMatch[0]}`
  }
  return `${base} ${clause}`
}

export function buildUpdateSQL(dbType, schema, table, pkCols, pkValues, changedValues) {
  const set = Object.entries(changedValues)
    .map(([c, v]) => `${quoteIdent(dbType, c)} = ${quoteValue(v)}`)
    .join(', ')
  const where = pkCols.map((c) => `${quoteIdent(dbType, c)} = ${quoteValue(pkValues[c])}`).join(' AND ')
  return `UPDATE ${qualifiedTable(dbType, schema, table)} SET ${set} WHERE ${where}`
}

export function buildInsertSQL(dbType, schema, table, values) {
  const cols = Object.keys(values)
  return `INSERT INTO ${qualifiedTable(dbType, schema, table)} (${cols.map((c) => quoteIdent(dbType, c)).join(', ')}) VALUES (${cols
    .map((c) => quoteValue(values[c]))
    .join(', ')})`
}

export function buildDeleteSQL(dbType, schema, table, pkCols, pkValues) {
  const where = pkCols.map((c) => `${quoteIdent(dbType, c)} = ${quoteValue(pkValues[c])}`).join(' AND ')
  return `DELETE FROM ${qualifiedTable(dbType, schema, table)} WHERE ${where}`
}

// Minimal CSV parser/serializer (RFC 4180: quoted fields, "" escapes a
// literal quote, fields may contain commas/newlines when quoted). Kept
// dependency-free since navoro avoids adding heavy libraries for one
// feature.
export function parseCSV(text) {
  const rows = []
  let row = []
  let field = ''
  let inQuotes = false
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (inQuotes) {
      if (c === '"') {
        if (text[i + 1] === '"') {
          field += '"'
          i++
        } else {
          inQuotes = false
        }
      } else {
        field += c
      }
    } else if (c === '"') {
      inQuotes = true
    } else if (c === ',') {
      row.push(field)
      field = ''
    } else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++
      row.push(field)
      rows.push(row)
      row = []
      field = ''
    } else {
      field += c
    }
  }
  if (field !== '' || row.length > 0) {
    row.push(field)
    rows.push(row)
  }
  return rows.filter((r) => !(r.length === 1 && r[0] === ''))
}

export function toCSV(columns, rows) {
  const escape = (v) => {
    const s = v === null || v === undefined ? '' : String(v)
    return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
  }
  const lines = [columns.map(escape).join(',')]
  for (const row of rows) lines.push(row.map(escape).join(','))
  return lines.join('\r\n')
}

// Splits a .sql script into individual statements on top-level semicolons,
// ignoring semicolons inside '...' or "..." string literals and skipping
// -- line comments. Good enough for the scripts navoro itself generates
// (backup) and typical hand-written restore scripts; it isn't a full SQL
// parser (e.g. doesn't understand dollar-quoted Postgres function bodies).
export function splitStatements(script) {
  const statements = []
  let current = ''
  let inString = null // "'" or '"'
  for (let i = 0; i < script.length; i++) {
    const c = script[i]
    if (inString) {
      current += c
      if (c === inString) {
        if (script[i + 1] === inString) {
          current += script[++i]
        } else {
          inString = null
        }
      }
      continue
    }
    if (c === "'" || c === '"') {
      inString = c
      current += c
      continue
    }
    if (c === '-' && script[i + 1] === '-') {
      while (i < script.length && script[i] !== '\n') i++
      continue
    }
    if (c === ';') {
      if (current.trim()) statements.push(current.trim())
      current = ''
      continue
    }
    current += c
  }
  if (current.trim()) statements.push(current.trim())
  return statements
}

export function downloadBlob(filename, content, mime) {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
