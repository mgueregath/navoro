import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { FiLoader, FiPlay, FiSquare, FiLogOut, FiPlus, FiX } from 'react-icons/fi'
import { RiDatabase2Line, RiArchiveDrawerLine, RiTableView } from 'react-icons/ri'
import { api } from '../api'
import Select from './Select'
import { useTranslation } from '../i18n'
import { applyOrderBy, qualifiedTable, stripOrderBy } from '../sql'
import QueryEditor from './QueryEditor'
import ResultsPanel from './ResultsPanel'
import NewTabModal from './NewTabModal'
import UsersPanel from './UsersPanel'

let nextTabId = 1

// label is null until a table is opened into a tab (which sets it to the
// table name) — the default "Query N" placeholder is rendered via t() at
// display time instead of baked in here, since this isn't a component.
// sortState tracks the column/direction currently driving the query's
// ORDER BY (see sortByColumn below) so the grid header can show the right
// arrow and the next click can cycle asc → desc → none correctly. Each tab
// carries its own conn ({connId, dbType, label}) since "+" can bind a new
// tab to any currently open connection, not just the one the Sidebar tree
// currently has expanded.
function newTab(conn, sql = '', tableCtx = null, db = '', schema = '') {
  return { id: nextTabId++, kind: 'query', label: null, conn, sql, tableCtx, db, schema, sortState: null, result: null, error: '', elapsedMs: null }
}

// A "tool" tab hosts a full-panel engine tool (currently just user/permission
// management) instead of a query editor — same tab bar, same conn-scoping,
// but its content area renders a dedicated component. label is fixed since
// there's no query text to derive one from, and there's always at most one
// tool tab per (connId, tool) pair — see the pendingOpenTool effect below.
function newToolTab(conn, tool, label) {
  return { id: nextTabId++, kind: 'tool', tool, label, conn, sql: '', tableCtx: null, db: '', schema: '', sortState: null, result: null, error: '', elapsedMs: null }
}

const MAX_SCHEMA_TABLES = 60

export default function Workspace({ workspace, pendingOpenTable, pendingOpenTool, onDisconnect, openConnections, onConnectionClosed, tabsPortalTarget }) {
  const { t } = useTranslation()
  const primaryConn = { connId: workspace.connId, dbType: workspace.dbType, label: workspace.label }
  const [databases, setDatabases] = useState([])
  const [tabs, setTabs] = useState([]) // starts empty — no default tab
  const [activeTabId, setActiveTabId] = useState(null)
  const [editMetadata, setEditMetadata] = useState(null)
  const [schemaCompletion, setSchemaCompletion] = useState({})
  const [showNewTab, setShowNewTab] = useState(false)
  const [capabilities, setCapabilities] = useState(null)
  const lastOpenedTable = useRef(null)
  const lastOpenedTool = useRef(null)

  const TOOL_LABELS = { users: t('sidebar.usersAndPermissions') }

  useEffect(() => {
    if (!primaryConn.connId) return
    api
      .capabilities(primaryConn.connId)
      .then(setCapabilities)
      .catch(() => setCapabilities(null))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [primaryConn.connId])

  const activeTab = tabs.find((t) => t.id === activeTabId) || null
  const running = !!activeTab?.running
  const editCols = editMetadata?.tabId === activeTabId ? editMetadata?.columns : null

  useEffect(() => {
    if (!pendingOpenTable || pendingOpenTable === lastOpenedTable.current) return
    lastOpenedTable.current = pendingOpenTable
    const { connId, db, schema, table, preview } = pendingOpenTable
    if (connId !== primaryConn.connId) return

    // Re-opening a table that's already open in a tab (e.g. double-clicking
    // it again in the tree) switches to that tab instead of creating a
    // duplicate — otherwise it'd silently replace an already-sorted tab
    // with a fresh, unsorted one every time.
    const existing = tabs.find(
      (t) =>
        t.conn.connId === primaryConn.connId &&
        t.tableCtx &&
        t.tableCtx.db === db &&
        t.tableCtx.schema === schema &&
        t.tableCtx.table === table,
    )
    if (existing) {
      if (existing.preview && !preview) updateTab(existing.id, { preview: false })
      setActiveTabId(existing.id)
      return
    }

    const { dbType } = primaryConn
    const qualified = qualifiedTable(dbType, dbType === 'firebird' ? '' : schema, table)
    let sql = `SELECT * FROM ${qualified} LIMIT 100;`
    if (dbType === 'sqlserver') sql = `SELECT TOP (100) * FROM ${qualified};`
    if (dbType === 'oracle') sql = `SELECT * FROM ${qualified} FETCH FIRST 100 ROWS ONLY`
    if (dbType === 'firebird') sql = `SELECT FIRST 100 * FROM ${qualified}`
    const tab = newTab(primaryConn, sql, { db, schema, table }, db, schema)
    tab.label = table
    tab.preview = preview
    // A fresh ID keeps late responses from overwriting the next preview.
    const previous = preview && tabs.find((item) => item.preview)
    previous?.controller?.abort()
    setTabs((items) =>
      previous ? items.map((item) => (item.id === previous.id ? tab : item)) : [...items, tab],
    )
    setActiveTabId(tab.id)
    // Run immediately instead of waiting for the user to press Ejecutar —
    // opening a table from the tree is a request to see its data, not just
    // to stage a query.
    run(tab, { automatic: true })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pendingOpenTable])

  // Opens (or switches to, if already open) a full-panel tool tab — e.g.
  // "Usuarios y permisos" from the Sidebar's connection menu — scoped to
  // this Workspace's primary connection, same dedupe pattern as
  // pendingOpenTable above.
  useEffect(() => {
    if (!pendingOpenTool || pendingOpenTool === lastOpenedTool.current) return
    lastOpenedTool.current = pendingOpenTool
    const { tool } = pendingOpenTool

    const existing = tabs.find((t) => t.conn.connId === primaryConn.connId && t.kind === 'tool' && t.tool === tool)
    if (existing) {
      setActiveTabId(existing.id)
      return
    }

    const tab = newToolTab(primaryConn, tool, TOOL_LABELS[tool] || tool)
    setTabs((t) => [...t, tab])
    setActiveTabId(tab.id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pendingOpenTool])

  // Best-effort schema map for the SQL editor's autocomplete: table names,
  // plus their columns fetched in parallel, capped so a huge database
  // doesn't fire hundreds of requests on every db switch. Scoped to the
  // active tab's own connection/database.
  useEffect(() => {
    if (!activeTab?.conn?.connId || !activeTab.db) {
      setSchemaCompletion({})
      return
    }
    let cancelled = false
    const { connId } = activeTab.conn
    const db = activeTab.db
    const schema = activeTab.schema || ''
    setSchemaCompletion({})
    api.treeTables(connId, db, schema, 'background').then(async (tables) => {
      if (cancelled || !tables) return
      // Keep only two reads outstanding so a schema switch can stop the rest.
      const pending = tables.slice(0, MAX_SCHEMA_TABLES).values()
      const entries = []
      async function collect() {
        for (const tbl of pending) {
          if (cancelled) return
          const cols = await api.completionColumns(connId, db, schema, tbl).catch(() => [])
          entries.push([tbl, (cols || []).map((c) => c.name)])
        }
      }
      await Promise.all([collect(), collect()])
      if (!cancelled) setSchemaCompletion(Object.fromEntries(entries))
    }).catch(() => {})
    return () => {
      cancelled = true
    }
  }, [activeTab?.conn?.connId, activeTab?.db, activeTab?.schema])

  // Databases available for the active tab's own connection — drives the
  // db selector shown for ad-hoc (non-table-bound) tabs.
  useEffect(() => {
    if (!activeTab?.conn?.connId) {
      setDatabases([])
      return
    }
    api.databases(activeTab.conn.connId).then((dbs) => setDatabases(dbs || []))
  }, [activeTab?.conn?.connId])

  // Columns (with PK markers) for the active tab's bound table, if any —
  // drives whether the results grid offers inline editing.
  useEffect(() => {
    const ctx = activeTab?.tableCtx
    if (!ctx || !activeTab?.conn?.connId) {
      setEditMetadata(null)
      return
    }
    let cancelled = false
    api
      .columns(activeTab.conn.connId, ctx.db, ctx.schema, ctx.table)
      .then((cols) => !cancelled && setEditMetadata({ tabId: activeTab.id, columns: cols || [] }))
      .catch(() => !cancelled && setEditMetadata(null))
    return () => {
      cancelled = true
    }
  }, [activeTab?.conn?.connId, activeTab?.id, activeTab?.tableCtx])

  const updateTab = (id, patch) => setTabs((ts) => ts.map((t) => (t.id === id ? { ...t, ...patch } : t)))

  const createTab = ({ conn, db, schema }) => {
    const tab = newTab(conn, '', null, db, schema)
    setTabs((t) => [...t, tab])
    setActiveTabId(tab.id)
    setShowNewTab(false)
  }

  const closeTab = (id) => {
    tabs.find((tab) => tab.id === id)?.controller?.abort()
    setTabs((ts) => {
      const remaining = ts.filter((t) => t.id !== id)
      if (activeTabId === id) setActiveTabId(remaining.length ? remaining[remaining.length - 1].id : null)
      return remaining
    })
  }

  // tab defaults to the active one — an explicit override lets the
  // pendingOpenTable effect above run a tab it just created without
  // waiting for React state to catch up first.
  const run = async (tab = activeTab, { automatic = false, analyze } = {}) => {
    if (!tab || tab.running || !tab.sql.trim()) return
    const controller = new AbortController()
    updateTab(tab.id, {
      running: true,
      controller,
      preview: automatic && tab.preview,
      result: null,
      elapsedMs: null,
      error: '',
    })
    const started = performance.now()
    try {
      const { connId } = tab.conn
      let result
      if (automatic) {
        result = await api.openTable(connId, tab.db, tab.sql, controller.signal, tab.preview)
      } else if (analyze !== undefined) {
        result = await api.explain(connId, tab.db, tab.sql, analyze, controller.signal)
      } else {
        result = await api.query(connId, tab.db, tab.sql, controller.signal)
      }
      const elapsedMs = Math.round(performance.now() - started)
      if (result.error) {
        updateTab(tab.id, { result: null, error: result.error, elapsedMs })
      } else {
        updateTab(tab.id, { result, error: '', elapsedMs })
      }
    } catch (e) {
      if (e.name !== 'AbortError') {
        updateTab(tab.id, { result: null, error: String(e.message || e), elapsedMs: null })
      }
    } finally {
      updateTab(tab.id, { running: false, controller: null })
    }
  }

  const stopQuery = () => activeTab?.controller?.abort()

  // Clicking a results-grid header rewrites the active tab's query instead
  // of reordering rows in memory — the query is often LIMIT-capped, so an
  // in-memory sort would only reorder whichever rows happened to come
  // back, not the true top/bottom of the full table. Cycles asc → desc →
  // no sort (which restores the query to how it was before sorting).
  const sortByColumn = (column) => {
    if (running || !activeTab) return
    const current = activeTab.sortState
    if (current?.col === column && current.dir === 'DESC') {
      const sql = stripOrderBy(activeTab.sql)
      const updated = { ...activeTab, sql, sortState: null }
      updateTab(activeTab.id, { sql, sortState: null })
      run(updated)
      return
    }
    const dir = current?.col === column && current.dir === 'ASC' ? 'DESC' : 'ASC'
    const sql = applyOrderBy(activeTab.sql, activeTab.conn.dbType, column, dir)
    const sortState = { col: column, dir }
    const updated = { ...activeTab, sql, sortState }
    updateTab(activeTab.id, { sql, sortState })
    run(updated)
  }

  const setActiveDb = (db) => updateTab(activeTab.id, { db })

  // Disconnects whichever connection the active tab is on — not
  // necessarily this Workspace's "primary" connection, since "+" can open
  // tabs against any other already-open connection — and closes every tab
  // bound to it. Only falls back to closing the whole panel (onDisconnect)
  // when that leaves no tabs at all.
  const disconnectActive = () => {
    if (!activeTab) return
    const closingConnId = activeTab.conn.connId
    const label = activeTab.conn.label
    if (!confirm(t('workspace.confirmDisconnect', { label }))) return

    api.disconnect(closingConnId).catch(() => {})
    onConnectionClosed?.(closingConnId)

    const remaining = tabs.filter((tab) => tab.conn.connId !== closingConnId)
    setTabs(remaining)
    setActiveTabId(remaining.length ? remaining[remaining.length - 1].id : null)

    if (remaining.length === 0) onDisconnect?.()
  }

  const tabsBar = (
    <div className="query-tabs">
      {tabs.map((tab) => (
        <div
          key={tab.id}
          className={`query-tab${tab.id === activeTabId ? ' on' : ''}`}
          onClick={() => setActiveTabId(tab.id)}
          onDoubleClick={() => tab.preview && updateTab(tab.id, { preview: false })}
        >
          {tab.running && <FiLoader className="spin" size={13} role="img" aria-label={t('common.loading')} />}
          {tab.preview ? <em>{tab.label}</em> : tab.label || t('workspace.queryTabLabel', { n: tab.id })}
          <span
            className="query-tab-close"
            onClick={(e) => {
              e.stopPropagation()
              closeTab(tab.id)
            }}
          >
            <FiX title={t('common.close')} />
          </span>
        </div>
      ))}
      <button className="query-tab-add" onClick={() => setShowNewTab(true)}>
        <FiPlus title={t('workspace.newTabTitle')} />
      </button>
    </div>
  )

  return (
    <div className="workspace">
      {/* Rendered into the app-wide title bar (see App.jsx) when it's ready,
          so tabs sit next to the logo instead of taking their own row —
          falls back to this normal spot until that portal target mounts. */}
      {tabsPortalTarget ? createPortal(tabsBar, tabsPortalTarget) : tabsBar}

      {!activeTab && <div className="empty-hint" style={{ margin: 'auto' }}>{t('workspace.noTabsHint')}</div>}

      {activeTab?.kind === 'tool' && activeTab.tool === 'users' && <UsersPanel connId={activeTab.conn.connId} />}

      {activeTab?.kind === 'query' && (
        <>
          <div className="query-toolbar">
            {activeTab.tableCtx ? (
              <span className="query-ctx-breadcrumb">
                <RiDatabase2Line size={12} />
                {activeTab.tableCtx.db}
                {activeTab.tableCtx.schema && (
                  <>
                    <span className="query-ctx-sep">/</span>
                    <RiArchiveDrawerLine size={12} />
                    {activeTab.tableCtx.schema}
                  </>
                )}
                <span className="query-ctx-sep">/</span>
                <RiTableView size={12} />
                {activeTab.tableCtx.table}
              </span>
            ) : (
              <Select label={t('topBar.selectDatabase')} className="input query-ctx-dbsel" value={activeTab.db} onChange={setActiveDb}>
                <option value="">{t('topBar.selectDatabase')}</option>
                {databases.map((d) => (
                  <option key={d} value={d}>
                    {d}
                  </option>
                ))}
              </Select>
            )}

            {running ? (
              <button className="btn btn-icon btn-sm" onClick={stopQuery}>
                <FiSquare size={11} /> {t('topBar.stop')}
              </button>
            ) : (
              <button className="btn btn-primary btn-icon btn-sm" onClick={() => run()}>
                <FiPlay size={11} /> {t('topBar.run')}
              </button>
            )}

            {!running && capabilities?.explain && (
              <>
                <button className="btn btn-icon btn-sm" disabled={!activeTab?.sql.trim()} onClick={() => run(activeTab, { analyze: false })}>
                  {t('topBar.explain')}
                </button>
                <button className="btn btn-icon btn-sm" disabled={!activeTab?.sql.trim()} onClick={() => run(activeTab, { analyze: true })}>
                  {t('topBar.explainAnalyze')}
                </button>
              </>
            )}

            {onDisconnect && (
              <button className="btn btn-icon btn-sm" title={t('common.disconnect')} onClick={disconnectActive}>
                <FiLogOut size={11} />
              </button>
            )}
          </div>
          <QuerySplit>
            <QueryEditor
              key={activeTab.id}
              value={activeTab.sql}
              onChange={(v) => updateTab(activeTab.id, { sql: v, preview: false })}
              onRun={run}
              running={running}
              schema={schemaCompletion}
            />
            <ResultsPanel
              result={activeTab.result}
              error={activeTab.error}
              elapsedMs={activeTab.elapsedMs}
              running={running}
              sortState={activeTab.sortState}
              onSort={sortByColumn}
              editable={
                activeTab.tableCtx && editCols
                  ? {
                      connId: activeTab.conn.connId,
                      dbType: activeTab.conn.dbType,
                      tableCtx: activeTab.tableCtx,
                      columns: editCols,
                      onMutated: () => run(),
                    }
                  : null
              }
            />
          </QuerySplit>
        </>
      )}

      {showNewTab && (
        <NewTabModal
          connections={openConnections?.length ? openConnections : [primaryConn]}
          defaultConnId={primaryConn.connId}
          onCreate={createTab}
          onClose={() => setShowNewTab(false)}
        />
      )}
    </div>
  )
}

function QuerySplit({ children }) {
  const { t } = useTranslation()
  const [dragging, setDragging] = useState(false)
  const [editorPercent, setEditorPercent] = useState(40)
  const resize = (value) => setEditorPercent(Math.max(15, Math.min(85, Math.round(value))))

  function drag(event) {
    const handle = event.currentTarget
    if (!handle.hasPointerCapture(event.pointerId)) return
    const { top, height } = handle.parentElement.getBoundingClientRect()
    const available = height - handle.offsetHeight
    if (available > 0) resize(((event.clientY - top - handle.offsetHeight / 2) / available) * 100)
  }

  return (
    <div
      className="query-split"
      style={{ gridTemplateRows: `minmax(0, ${editorPercent}fr) 8px minmax(0, ${100 - editorPercent}fr)` }}
    >
      {children[0]}
      <div
        className="results-resizer"
        data-dragging={dragging}
        role="separator"
        aria-label={t('workspace.resizeResults')}
        aria-orientation="horizontal"
        aria-valuemin={15}
        aria-valuemax={85}
        aria-valuenow={editorPercent}
        tabIndex={0}
        onPointerDown={(event) => {
          if (event.button !== 0) return
          event.preventDefault()
          event.currentTarget.setPointerCapture(event.pointerId)
          setDragging(true)
        }}
        onLostPointerCapture={() => setDragging(false)}
        onPointerMove={drag}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return
          event.preventDefault()
          resize(editorPercent + (event.key === 'ArrowUp' ? -5 : 5))
        }}
      />
      {children[1]}
    </div>
  )
}
