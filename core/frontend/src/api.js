// Reads the config injected server-side (embedded/condui mode) or left as
// {} (standalone mode) — see core/html.go RenderIndexHTML.
export function readConfig() {
  const el = document.getElementById('navoro-config')
  try {
    return JSON.parse(el?.textContent || '{}')
  } catch {
    return {}
  }
}

const config = readConfig()
export const STANDALONE = !config.session
const API_BASE = config.apiBase || ''

// Mirrors core/manager.go's NormalizeDbType — keep both in sync when adding
// an engine. Free-form strings (from saved connections or the old
// PLACEHOLDER_DBTYPE embedded mode) map to a canonical driver name.
export function normalizeType(t) {
  const l = (t || '').toLowerCase()
  if (l.includes('postgres') || l.includes('timescale') || l.includes('cockroach') || l.includes('questdb')) return 'postgresql'
  if (l.includes('mariadb')) return 'mariadb'
  if (l.includes('mysql')) return 'mysql'
  if (l.includes('sqlserver') || l.includes('mssql') || l.includes('azuresql')) return 'sqlserver'
  if (l.includes('oracle')) return 'oracle'
  if (l.includes('clickhouse')) return 'clickhouse'
  if (l.includes('snowflake')) return 'snowflake'
  if (l.includes('firebird')) return 'firebird'
  if (l.includes('redis')) return 'redis'
  if (l.includes('cassandra')) return 'cassandra'
  if (l.includes('influxdb2') || l.includes('influx2')) return 'influxdb2'
  if (l.includes('influxdb3') || l.includes('influx3') || l.includes('influxdb') || l.includes('influx')) return 'influxdb3'
  if (l.includes('neo4j')) return 'neo4j'
  if (l.includes('elastic')) return 'elasticsearch'
  if (l.includes('mongo')) return 'mongodb'
  return l
}

// Brand-consistent accent color per engine, used for sidebar dots and the
// connection type badge.
export const TYPE_COLOR = {
  postgresql: 'var(--teal)',
  mariadb: '#b56ce0',
  mysql: '#e07a3f',
  sqlite: 'var(--gray-700)',
  sqlserver: '#a91d22',
  oracle: '#f80000',
  clickhouse: '#faff69',
  snowflake: '#29b5e8',
  firebird: '#f2a71b',
  redis: '#d82c20',
  cassandra: '#1287b1',
  questdb: '#ce2b64',
  influxdb3: '#22adf6',
  influxdb2: '#4591ed',
  neo4j: '#008cc1',
  elasticsearch: '#fec514',
  mongodb: '#47a248',
}

export const TYPE_LABEL = {
  postgresql: 'PostgreSQL',
  cockroach: 'CockroachDB',
  mysql: 'MySQL',
  mariadb: 'MariaDB',
  sqlite: 'SQLite',
  sqlserver: 'SQL Server',
  oracle: 'Oracle',
  clickhouse: 'ClickHouse',
  snowflake: 'Snowflake',
  firebird: 'Firebird',
  redis: 'Redis',
  cassandra: 'Cassandra',
  questdb: 'QuestDB',
  influxdb3: 'InfluxDB 3.x',
  influxdb2: 'InfluxDB 2.x',
  neo4j: 'Neo4j',
  elasticsearch: 'Elasticsearch',
  mongodb: 'MongoDB',
}

const DEFAULT_USER = {
  postgresql: 'postgres',
  mysql: 'root',
  mariadb: 'root',
  sqlserver: 'sa',
  oracle: 'system',
  clickhouse: 'default',
  snowflake: '',
  firebird: 'sysdba',
  questdb: 'admin',
  cassandra: 'cassandra',
  neo4j: 'neo4j',
  elasticsearch: 'elastic',
  mongodb: '',
}

export function defaultUser(normalizedType) {
  return DEFAULT_USER[normalizedType] || ''
}

async function request(path, opts) {
  const res = await fetch(API_BASE + path, {
    headers: { 'Content-Type': 'application/json' },
    ...opts,
  })
  if (!res.ok) {
    const text = await res.text()
    let message = text
    try {
      message = JSON.parse(text).error || text
    } catch {
      /* not JSON */
    }
    throw new Error(message)
  }
  const ct = res.headers.get('content-type') || ''
  return ct.includes('application/json') ? res.json() : null
}

export const api = {
  // vault
  vaultStatus: () => request('/vault-api/status'),
  vaultSetup: (password) => request('/vault-api/setup', { method: 'POST', body: JSON.stringify({ password }) }),
  vaultUnlock: (password) => request('/vault-api/unlock', { method: 'POST', body: JSON.stringify({ password }) }),
  vaultLock: () => request('/vault-api/lock', { method: 'POST' }),

  // connections
  listConnections: () => request('/connections-api/list'),
  createConnection: (conn) => request('/connections-api/create', { method: 'POST', body: JSON.stringify(conn) }),
  updateConnection: (conn) => request('/connections-api/update', { method: 'POST', body: JSON.stringify(conn) }),
  deleteConnection: (id) => request('/connections-api/delete?id=' + encodeURIComponent(id), { method: 'DELETE' }),
  testConnection: (id) => request('/connections-api/test?id=' + encodeURIComponent(id), { method: 'POST' }),
  testConnectionParams: (conn) => request('/connections-api/test-params', { method: 'POST', body: JSON.stringify(conn) }),
  openConnection: (id) => request('/connections-api/open?id=' + encodeURIComponent(id), { method: 'POST' }),

  // db queries
  connect: (body) => request('/db-api/connect', { method: 'POST', body: JSON.stringify(body) }),
  disconnect: (connId) => request('/db-api/disconnect', { method: 'POST', body: JSON.stringify({ connId }) }),
  databases: (connId) => request(`/db-api/databases?connId=${encodeURIComponent(connId)}`),
  schemas: (connId, db) => request(`/db-api/schemas?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}`),
  tables: (connId, db, schema) =>
    request(`/db-api/tables?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}`),
  columns: (connId, db, schema, table) =>
    request(
      `/db-api/columns?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}&table=${encodeURIComponent(table)}`,
    ),
  indexes: (connId, db, schema, table) =>
    request(
      `/db-api/indexes?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}&table=${encodeURIComponent(table)}`,
    ),
  foreignKeys: (connId, db, schema, table) =>
    request(
      `/db-api/foreignkeys?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}&table=${encodeURIComponent(table)}`,
    ),
  query: (connId, db, sql, signal) => request('/db-api/query', { method: 'POST', body: JSON.stringify({ connId, db, sql }), signal }),
  credentials: {
    get: (type, port) => request(`/db-api/credentials?type=${encodeURIComponent(type)}&port=${port}`),
    save: (type, port, user, password) =>
      request('/db-api/credentials', { method: 'POST', body: JSON.stringify({ type, port, user, password }) }),
    clear: (type, port) => request('/db-api/credentials', { method: 'DELETE', body: JSON.stringify({ type, port }) }),
  },

  // key-value engines (Redis)
  kvDatabases: (connId) => request(`/kv-api/databases?connId=${encodeURIComponent(connId)}`),
  kvKeys: (connId, db, pattern) =>
    request(`/kv-api/keys?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&pattern=${encodeURIComponent(pattern || '')}`),
  kvGetValue: (connId, db, key) =>
    request(`/kv-api/value?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&key=${encodeURIComponent(key)}`),
  kvSetValue: (connId, db, key, value) =>
    request('/kv-api/value', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Key: key, Value: value }) }),
  kvDeleteKey: (connId, db, key) =>
    request('/kv-api/value', { method: 'DELETE', body: JSON.stringify({ ConnID: connId, DB: db, Key: key }) }),
}

// Engines with their own browsing paradigm (key browser) instead of the
// relational database→schema→table tree. Mirrors core.IsKVEngine.
export const KV_ENGINES = new Set(['redis', 'elasticsearch', 'mongodb'])

export { config }
