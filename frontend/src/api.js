import { cancelPending, enqueue } from './requestPool'
import { catalogCache, clearTableCaches, metadataCache, previewCache, treeCache } from './tableCache'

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

// Only macOS's native window chrome overlays traffic-light buttons on top
// of the web content (see main.go's FullSizeContent) — Sidebar.jsx uses
// this to reserve space for them instead of letting the brand logo render
// underneath.
export const IS_MAC = typeof navigator !== 'undefined' && /Mac|iPhone|iPod|iPad/.test(navigator.userAgent || navigator.platform || '')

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

function pooledRequest(connId, path, opts, priority) {
  return enqueue(connId, () => request(path, opts), priority, opts?.signal)
}

function treeRequest(kind, params, priority) {
  const path = `/db-api/${kind}?${new URLSearchParams(params)}`
  return treeCache.read(params.connId, path, () => pooledRequest(params.connId, path, undefined, priority))
}

function postgresCatalog(connId, db, priority) {
  const key = JSON.stringify([connId, db])
  const path = `/db-api/postgres-catalog?${new URLSearchParams({ connId, db })}`
  return catalogCache.read(connId, key, () => pooledRequest(connId, path, undefined, priority))
}

// A pending snapshot belongs to the same callers as a completed one. Drivers
// without snapshots and failed preloads fall back to the individual endpoints.
async function cachedSchema(connId, db, schema) {
  const pending = catalogCache.lookup(JSON.stringify([connId, db]))
  if (!pending) return null
  const catalog = await pending.catch(() => null)
  const name = schema || 'public'
  return catalog && Object.hasOwn(catalog, name) ? catalog[name] : null
}

async function tableMetadata(kind, connId, db, schema, table, { fresh, priority } = {}) {
  const params = new URLSearchParams({ connId, db, schema: schema || '', table })
  const path = `/db-api/${kind}?${params}`
  if (fresh) return pooledRequest(connId, path)
  const tables = await cachedSchema(connId, db, schema)
  if (tables && Object.hasOwn(tables, table)) return tables[table][kind]
  return metadataCache.read(connId, path, () => pooledRequest(connId, path, undefined, priority))
}

const preloads = new Map()

export function preloadTree(connId, type, databases) {
  preloads.get(connId)?.()
  let stopped = false
  const stop = () => {
    stopped = true
    if (preloads.get(connId) === stop) preloads.delete(connId)
  }
  preloads.set(connId, stop)

  // Two workers share a FIFO. Listing the tree takes priority over individual
  // detail requests. Foreground reads share the very same cache promises.
  const queue = databases.map((db) => async () => {
    if (type === 'postgresql') {
      try {
        await postgresCatalog(connId, db, 'background')
        return
      } catch {
        if (stopped) return
      }
    }
    const schemas = await treeRequest('schemas', { connId, db }, 'background')
    for (const schema of schemas?.length ? schemas : ['']) {
      queue.push(async () => {
        const tables = await api.treeTables(connId, db, schema, 'background')
        for (const table of tables || []) {
          for (const kind of ['columns', 'indexes', 'foreignkeys']) {
            queue.push(() => tableMetadata(kind, connId, db, schema, table, { priority: 'background' }))
          }
        }
      })
    }
  })
  let next = 0
  async function worker() {
    while (!stopped && next < queue.length) {
      const task = queue[next++]
      try {
        await task()
      } catch {
        // A restricted database or table must not block other branches.
      }
    }
  }
  Promise.all([worker(), worker()]).finally(stop)
  return stop
}

// Manual SQL can include multiple statements. Invalidate conservatively,
// including reads started before a write has finished.
function changingRequest(connId, path, opts) {
  if (connId == null) {
    for (const stop of preloads.values()) stop()
  } else if (path === '/db-api/disconnect') {
    preloads.get(connId)?.()
  }
  clearTableCaches(connId)
  const closing = connId == null || path === '/db-api/disconnect'
  if (closing) cancelPending(connId)
  const operation = closing ? request(path, opts) : pooledRequest(connId, path, opts, 'query')
  return operation.finally(() => clearTableCaches(connId))
}

export const api = {
  // vault
  vaultStatus: () => request('/vault-api/status'),
  vaultSetup: (password) => request('/vault-api/setup', { method: 'POST', body: JSON.stringify({ password }) }),
  vaultUnlock: (password) => request('/vault-api/unlock', { method: 'POST', body: JSON.stringify({ password }) }),
  vaultLock: () => changingRequest(null, '/vault-api/lock', { method: 'POST' }),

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
  disconnect: (connId) => changingRequest(connId, '/db-api/disconnect', { method: 'POST', body: JSON.stringify({ connId }) }),
  databases: (connId) => treeRequest('databases', { connId }),
  schemas: (connId, db) => treeRequest('schemas', { connId, db }),
  treeSchemas: async (connId, db, type) => {
    if (STANDALONE && type === 'postgresql') {
      const catalog = await postgresCatalog(connId, db).catch(() => null)
      if (catalog) return Object.keys(catalog)
    }
    return api.schemas(connId, db)
  },
  treeTables: async (connId, db, schema, priority) => {
    const tables = await cachedSchema(connId, db, schema)
    if (tables) return Object.keys(tables)
    return treeRequest('tables', { connId, db, schema: schema || '' }, priority)
  },
  tables: (connId, db, schema) =>
    pooledRequest(connId, `/db-api/tables?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}`),
  columns: (connId, db, schema, table) => tableMetadata('columns', connId, db, schema, table),
  completionColumns: (connId, db, schema, table) => tableMetadata('columns', connId, db, schema, table, { priority: 'background' }),
  freshColumns: (connId, db, schema, table) => tableMetadata('columns', connId, db, schema, table, { fresh: true }),
  indexes: (connId, db, schema, table) => tableMetadata('indexes', connId, db, schema, table),
  foreignKeys: (connId, db, schema, table) => tableMetadata('foreignkeys', connId, db, schema, table),
  openTable: (connId, db, sql, signal, preview) => {
    const body = JSON.stringify({ connId, db, sql })
    const load = () => pooledRequest(connId, '/db-api/query', { method: 'POST', body, signal }, 'query')
    return preview ? previewCache.read(connId, body, load, signal) : load()
  },
  query: (connId, db, sql, signal) =>
    changingRequest(connId, '/db-api/query', { method: 'POST', body: JSON.stringify({ connId, db, sql }), signal }),
  credentials: {
    get: (type, port) => request(`/db-api/credentials?type=${encodeURIComponent(type)}&port=${port}`),
    save: (type, port, user, password) =>
      request('/db-api/credentials', { method: 'POST', body: JSON.stringify({ type, port, user, password }) }),
    clear: (type, port) => request('/db-api/credentials', { method: 'DELETE', body: JSON.stringify({ type, port }) }),
  },

  // key-value engines (Redis)
  kvDatabases: (connId) => pooledRequest(connId, `/kv-api/databases?connId=${encodeURIComponent(connId)}`),
  kvKeys: (connId, db, pattern) =>
    pooledRequest(connId, `/kv-api/keys?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&pattern=${encodeURIComponent(pattern || '')}`),
  kvGetValue: (connId, db, key) =>
    pooledRequest(connId, `/kv-api/value?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&key=${encodeURIComponent(key)}`),
  kvSetValue: (connId, db, key, value) =>
    request('/kv-api/value', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Key: key, Value: value }) }),
  kvDeleteKey: (connId, db, key) =>
    request('/kv-api/value', { method: 'DELETE', body: JSON.stringify({ ConnID: connId, DB: db, Key: key }) }),

  // ddl / backup-restore (relational + KV)
  capabilities: (connId) =>
    STANDALONE ? request(`/ddl-api/capabilities?connId=${encodeURIComponent(connId)}`) : Promise.resolve(null),
  createDatabase: (connId, name) => changingRequest(connId, '/ddl-api/create-database', { method: 'POST', body: JSON.stringify({ ConnID: connId, Name: name }) }),
  dropDatabase: (connId, name) => changingRequest(connId, '/ddl-api/drop-database', { method: 'POST', body: JSON.stringify({ ConnID: connId, Name: name }) }),
  createSchema: (connId, db, schema) =>
    changingRequest(connId, '/ddl-api/create-schema', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Schema: schema }) }),
  dropSchema: (connId, db, schema) =>
    changingRequest(connId, '/ddl-api/drop-schema', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Schema: schema }) }),
  createTable: (connId, db, schema, table, columns) =>
    changingRequest(connId, '/ddl-api/create-table', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Schema: schema, Table: table, Columns: columns }) }),
  dropTable: (connId, db, schema, table) =>
    changingRequest(connId, '/ddl-api/drop-table', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Schema: schema, Table: table }) }),
  backup: (connId, db, schema, table, scope) =>
    request(
      `/ddl-api/backup?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}&schema=${encodeURIComponent(schema || '')}&table=${encodeURIComponent(table || '')}&scope=${encodeURIComponent(scope)}`,
    ),
  restore: (connId, db, script) => changingRequest(connId, '/ddl-api/restore', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Script: script }) }),

  // ddl / backup-restore (KV engines)
  kvCreateDatabase: (connId, name) => request('/ddl-api/kv-create-database', { method: 'POST', body: JSON.stringify({ ConnID: connId, Name: name }) }),
  kvDropDatabase: (connId, name) => request('/ddl-api/kv-drop-database', { method: 'POST', body: JSON.stringify({ ConnID: connId, Name: name }) }),
  kvCreateContainer: (connId, db, container) =>
    request('/ddl-api/kv-create-container', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Container: container }) }),
  kvDropContainer: (connId, db, container) =>
    request('/ddl-api/kv-drop-container', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Container: container }) }),
  kvBackup: (connId, db) => request(`/ddl-api/kv-backup?connId=${encodeURIComponent(connId)}&db=${encodeURIComponent(db)}`),
  kvRestore: (connId, db, script) => request('/ddl-api/kv-restore', { method: 'POST', body: JSON.stringify({ ConnID: connId, DB: db, Script: script }) }),

  // observability: explain / stats / sessions / users
  explain: (connId, db, query, analyze, signal) =>
    changingRequest(connId, '/obs-api/explain', { method: 'POST', signal, body: JSON.stringify({ ConnID: connId, DB: db, Query: query, Analyze: !!analyze }) }),
  stats: (connId) => request(`/obs-api/stats?connId=${encodeURIComponent(connId)}`),
  listSessions: (connId) => request(`/obs-api/sessions?connId=${encodeURIComponent(connId)}`),
  killSession: (connId, id) =>
    request(`/obs-api/sessions?connId=${encodeURIComponent(connId)}&id=${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listUsers: (connId) => request(`/obs-api/users?connId=${encodeURIComponent(connId)}`),
  createUser: (connId, username, password) =>
    request('/obs-api/users', { method: 'POST', body: JSON.stringify({ ConnID: connId, Username: username, Password: password }) }),
  dropUser: (connId, username) =>
    request(`/obs-api/users?connId=${encodeURIComponent(connId)}&username=${encodeURIComponent(username)}`, { method: 'DELETE' }),
  listGrants: (connId, username) => request(`/obs-api/grants?connId=${encodeURIComponent(connId)}&username=${encodeURIComponent(username)}`),
  grantPrivilege: (connId, username, privilege, db, schema, table) =>
    request('/obs-api/grant', {
      method: 'POST',
      body: JSON.stringify({ ConnID: connId, Username: username, Privilege: privilege, DB: db, Schema: schema, Table: table }),
    }),
  revokePrivilege: (connId, username, privilege, db, schema, table) =>
    request('/obs-api/revoke', {
      method: 'POST',
      body: JSON.stringify({ ConnID: connId, Username: username, Privilege: privilege, DB: db, Schema: schema, Table: table }),
    }),

  // app updates (standalone builds only — see app_update.go)
  appVersion: () => request('/update-api/version'),
  checkForUpdates: () => request('/update-api/check', { method: 'POST' }),
}

// Engines with their own browsing paradigm (key browser) instead of the
// relational database→schema→table tree. Mirrors core.IsKVEngine.
export const KV_ENGINES = new Set(['redis', 'elasticsearch', 'mongodb'])

export { config }
