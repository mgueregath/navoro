import { useEffect, useRef, useState } from 'react'
import {
  FiChevronRight,
  FiChevronDown,
  FiEdit2,
  FiTrash2,
  FiZap,
  FiLogOut,
  FiUpload,
  FiShare2,
  FiArchive,
  FiRefreshCw,
  FiLoader,
  FiActivity,
  FiBarChart2,
  FiUsers,
  FiPlus,
  FiCircle,
} from 'react-icons/fi'
import { RiDatabase2Line, RiArchiveDrawerLine, RiTableView } from 'react-icons/ri'
import { api, preloadTree, normalizeType, TYPE_COLOR, KV_ENGINES, STANDALONE } from '../api'
import { useTranslation } from '../i18n'
import ConnectionModal from './ConnectionModal'
import ContextMenu from './ContextMenu'
import ErrorModal from './ErrorModal'
import ImportCsvModal from './ImportCsvModal'
import SchemaDiagram from './SchemaDiagram'
import BackupRestoreModal from './BackupRestoreModal'
import StructureSyncModal from './StructureSyncModal'
import NamePromptModal from './NamePromptModal'
import CreateTableModal from './CreateTableModal'
import SessionsMonitor from './SessionsMonitor'
import StatsDashboard from './StatsDashboard'
import EngineIcon from '../engineIcons'

// Oracle exposes users as schemas even though it doesn't support CREATE SCHEMA here.
const SCHEMA_ENGINES = new Set(['postgresql', 'sqlserver', 'snowflake', 'oracle'])

export default function Sidebar({ embedded, onWorkspaceOpen, onTableSelect, onTableOpen, onOpenTool, onConnectionOpened, onConnectionClosed }) {
  const { t } = useTranslation()
  const [savedConnections, setConnections] = useState([])
  const connections = embedded
    ? [{ id: embedded.connId, name: embedded.label, dbType: embedded.dbType }]
    : savedConnections
  const [activeId, setActiveId] = useState(null)
  const [connectingId, setConnectingId] = useState(null) // connection currently being dialed
  const [connectError, setConnectError] = useState(null) // string | null
  const [modalOpen, setModalOpen] = useState(false)
  const [editingConn, setEditingConn] = useState(null)

  // Tree state for the single currently-expanded connection.
  const treeVersion = useRef(0)
  const [connId, setConnId] = useState(null) // core.Manager connection id
  const [dbType, setDbType] = useState(null) // normalized type of the open connection
  const [databases, setDatabases] = useState([])
  const [expandedDb, setExpandedDb] = useState(null)
  const [schemasByDb, setSchemasByDb] = useState({})
  const [expandedSchema, setExpandedSchema] = useState(null)
  const [tablesByKey, setTablesByKey] = useState({})
  const [selected, setSelected] = useState(null) // "db|schema|table"

  const [loadingKey, setLoadingKey] = useState(null) // db name, or "db|schema" — node currently fetching its children
  const [ctxMenu, setCtxMenu] = useState(null) // {x, y, items}
  const [dbTool, setDbTool] = useState(null) // {type: 'import'|'er'|'backup'|'sync', db, schema, table, scope}
  const [importTable, setImportTable] = useState(null) // {db, schema, table} — prefilled target for the import modal
  const [capabilities, setCapabilities] = useState(null) // core.Capabilities for the open connection, or null
  const [nameModal, setNameModal] = useState(null) // {kind: 'database'|'schema'|'table', db, onSubmit}
  const [createTableModal, setCreateTableModal] = useState(null) // {db, schema}
  const [obsTool, setObsTool] = useState(null) // 'sessions' | 'stats' | 'users' | null

  // Backend connections that are currently open, keyed by saved-connection
  // id — independent of which one's tree is expanded (activeId). Collapsing
  // a connection's tree (clicking it again, or closing the "+" new-tab
  // picker's source) must NOT tear down its backend connection; re-expanding
  // an already-connected one must reuse its connId instead of dialing again.
  const [connectedConns, setConnectedConns] = useState({}) // { [conn.id]: {connId, dbType} }

  // Forces every "list X" fetch below to re-run against the backend instead
  // of relying on cached tree state — used after a create/drop so the tree
  // reflects the change immediately.
  const refreshDatabases = async () => {
    if (!connId) return
    const dbs = (await api.databases(connId)) || []
    setDatabases(dbs)
  }
  const refreshSchemas = async (db) => {
    const schemas = (await api.schemas(connId, db)) || []
    setSchemasByDb((s) => ({ ...s, [db]: schemas }))
    return schemas
  }
  const refreshTables = async (db, schema) => {
    const tables = (await api.tables(connId, db, schema)) || []
    setTablesByKey((t) => ({ ...t, [`${db}|${schema}`]: tables }))
  }

  const loadConnections = () => api.listConnections().then(setConnections).catch(() => {})
  useEffect(() => {
    if (!embedded) {
      loadConnections()
      return
    }
    // Condui already authenticated this connection. Never open a vault entry.
    openConnection(connections[0])
    return () => { treeVersion.current++ }
  }, [embedded])

  useEffect(() => {
    if (embedded || !connId || !databases.length || KV_ENGINES.has(dbType)) return
    return preloadTree(connId, dbType, databases)
  }, [embedded, connId, dbType, databases])

  const resetTree = () => {
    treeVersion.current++
    setLoadingKey(null)
    setConnectingId(null)
    setConnId(null)
    setDbType(null)
    setDatabases([])
    setExpandedDb(null)
    setSchemasByDb({})
    setExpandedSchema(null)
    setTablesByKey({})
    setSelected(null)
    setCapabilities(null)
  }

  // Fetches capabilities + the database list (or auto-expands the lone
  // database) for an already-established connection — shared by both the
  // fresh-connect and reuse-existing-connection paths below.
  const loadTree = async (id, nt, conn) => {
    const version = treeVersion.current
    api
      .capabilities(id)
      .then((caps) => version === treeVersion.current && setCapabilities(caps))
      .catch(() => {})
    // Key-value engines (Redis) have no database→schema→table tree — the
    // main-area KeyBrowser handles its own database/key listing instead.
    if (!KV_ENGINES.has(nt)) {
      const dbs = await api.databases(id)
      if (version !== treeVersion.current) return
      setDatabases(dbs || [])
      if ((dbs || []).length === 1) {
        expandDb(id, nt, dbs[0])
      }
    }
    onWorkspaceOpen?.({ connId: id, dbType: nt, label: conn.name })
  }

  const openConnection = async (conn) => {
    if (activeId === conn.id) {
      // Collapsing the tree only hides it — the backend connection stays
      // open (see disconnectConnection for the actual "Desconectar" action).
      setActiveId(null)
      resetTree()
      return
    }
    setActiveId(conn.id)
    resetTree()

    const version = treeVersion.current
    const existing = embedded || connectedConns[conn.id]
    setConnectingId(conn.id)
    try {
      const { connId: id } = existing || await api.openConnection(conn.id)
      const nt = existing?.dbType || normalizeType(conn.dbType)
      if (!existing) {
        setConnectedConns((m) => ({ ...m, [conn.id]: { connId: id, dbType: nt } }))
        onConnectionOpened?.({ connId: id, dbType: nt, label: conn.name })
      }
      if (version !== treeVersion.current) return
      setConnId(id)
      setDbType(nt)
      await loadTree(id, nt, conn)
    } catch (e) {
      if (version !== treeVersion.current) return
      setConnectError(t('sidebar.connectError', { name: conn.name, message: String(e.message || e) }))
      setActiveId(null)
    } finally {
      if (version === treeVersion.current) setConnectingId(null)
    }
  }

  // Actually tears down a connection's backend resources — bound to the
  // "Desconectar" context-menu action, separate from just collapsing the
  // tree (openConnection above).
  const disconnectConnection = (conn) => {
    const entry = connectedConns[conn.id]
    if (!entry) return
    api.disconnect(entry.connId).catch(() => {})
    onConnectionClosed?.(entry.connId)
    setConnectedConns((m) => {
      const { [conn.id]: _removed, ...rest } = m
      return rest
    })
    if (activeId === conn.id) {
      setActiveId(null)
      resetTree()
    }
  }

  const expandDb = async (id, type, db) => {
    const version = treeVersion.current
    setExpandedDb(db)
    if (id !== connId || !schemasByDb[db]) {
      setLoadingKey(db)
      try {
        const schemas = (await api.treeSchemas(id, db, type)) || []
        if (version !== treeVersion.current) return
        if (!SCHEMA_ENGINES.has(type)) {
          const schema = schemas[0] || ''
          const tables = (await api.treeTables(id, db, schema)) || []
          if (version !== treeVersion.current) return
          setTablesByKey((t) => ({ ...t, [`${db}|${schema}`]: tables }))
        }
        setSchemasByDb((s) => ({ ...s, [db]: schemas }))
      } catch (e) {
        if (version === treeVersion.current) setConnectError(String(e.message || e))
      } finally {
        if (version === treeVersion.current) setLoadingKey((current) => current === db ? null : current)
      }
    }
  }

  const toggleSchema = async (db, schema) => {
    const version = treeVersion.current
    const key = `${db}|${schema}`
    if (expandedSchema === key) {
      setExpandedSchema(null)
      return
    }
    setExpandedSchema(key)
    if (!tablesByKey[key]) {
      setLoadingKey(key)
      try {
        const tables = (await api.treeTables(connId, db, schema)) || []
        if (version !== treeVersion.current) return
        setTablesByKey((t) => ({ ...t, [key]: tables }))
      } catch (e) {
        if (version === treeVersion.current) setConnectError(String(e.message || e))
      } finally {
        if (version === treeVersion.current) setLoadingKey((current) => current === key ? null : current)
      }
    }
  }

  const selectTable = (db, schema, table) => {
    setSelected(`${db}|${schema}|${table}`)
    onTableSelect({ connId, db, schema, table })
  }

  const testConnection = async (conn) => {
    try {
      await api.testConnection(conn.id)
      setConnectError(t('sidebar.testSuccess', { name: conn.name }))
    } catch (e) {
      setConnectError(t('sidebar.testFailure', { name: conn.name, message: String(e.message || e) }))
    }
  }

  const deleteConnection = (conn) => {
    if (!confirm(t('sidebar.confirmDeleteConnection', { name: conn.name }))) return
    if (connectedConns[conn.id]) {
      disconnectConnection(conn)
    }
    api.deleteConnection(conn.id).then(loadConnections)
  }

  const openConnectionMenu = (e, conn) => {
    e.preventDefault()
    if (embedded) return
    e.stopPropagation()
    const isConnected = !!connectedConns[conn.id]
    const canCreateDb = activeId === conn.id && connId && capabilities?.createDatabase
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        {
          label: isConnected ? t('common.disconnect') : t('common.connect'),
          icon: <FiLogOut />,
          onClick: () => (isConnected ? disconnectConnection(conn) : openConnection(conn)),
        },
        { label: t('common.testConnection'), icon: <FiZap />, onClick: () => testConnection(conn) },
        { label: t('sidebar.editConnection'), icon: <FiEdit2 />, onClick: () => setEditingConn(conn) },
        ...(canCreateDb
          ? [
              {
                label: t('sidebar.createDatabase'),
                icon: <RiDatabase2Line />,
                onClick: () =>
                  setNameModal({
                    title: t('sidebar.createDatabase'),
                    onSubmit: async (name) => {
                      await api.createDatabase(connId, name)
                      await refreshDatabases()
                    },
                  }),
              },
            ]
          : []),
        ...(activeId === conn.id && connId && capabilities?.sessions
          ? [{ label: t('sidebar.activeSessions'), icon: <FiActivity />, onClick: () => setObsTool('sessions') }]
          : []),
        ...(activeId === conn.id && connId && capabilities?.stats
          ? [{ label: t('sidebar.engineStats'), icon: <FiBarChart2 />, onClick: () => setObsTool('stats') }]
          : []),
        ...(activeId === conn.id && connId && capabilities?.users
          ? [{ label: t('sidebar.usersAndPermissions'), icon: <FiUsers />, onClick: () => onOpenTool?.('users') }]
          : []),
        { separator: true },
        { label: t('sidebar.deleteConnection'), icon: <FiTrash2 />, danger: true, onClick: () => deleteConnection(conn) },
      ],
    })
  }

  const dropDatabase = async (db) => {
    if (!confirm(t('sidebar.confirmDropDatabase', { name: db }))) return
    try {
      await api.dropDatabase(connId, db)
      await refreshDatabases()
    } catch (e) {
      setConnectError(t('sidebar.dropError', { message: String(e.message || e) }))
    }
  }

  const dropSchema = async (db, schema) => {
    if (!confirm(t('sidebar.confirmDropSchema', { name: schema }))) return
    try {
      await api.dropSchema(connId, db, schema)
      await refreshSchemas(db)
    } catch (e) {
      setConnectError(t('sidebar.dropError', { message: String(e.message || e) }))
    }
  }

  const dropTable = async (db, schema, table) => {
    if (!confirm(t('sidebar.confirmDropTable', { name: table }))) return
    try {
      await api.dropTable(connId, db, schema, table)
      await refreshTables(db, schema)
      if (selected === `${db}|${schema}|${table}`) setSelected(null)
    } catch (e) {
      setConnectError(t('sidebar.dropError', { message: String(e.message || e) }))
    }
  }

  // flat: this engine's tree collapses the schema level (MySQL, SQLite —
  // one implicit schema per database), so "the database" and "the schema"
  // are effectively the same scope and the ER diagram belongs here. When
  // there are real, separate schemas (Postgres, SQL Server), a whole
  // database usually spans several unrelated schemas — diagramming across
  // all of them would mix unrelated tables together, so ER diagram moves
  // to the schema's own context menu instead (openSchemaMenu below).
  const openDatabaseMenu = (e, db, flat) => {
    e.preventDefault()
    if (embedded) return
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        ...(flat ? [{ label: t('common.erDiagram'), icon: <FiShare2 />, onClick: () => setDbTool({ type: 'er', db, schema: '' }) }] : []),
        { label: t('sidebar.importCsvEllipsis'), icon: <FiUpload />, onClick: () => (setImportTable(null), setDbTool({ type: 'import', db })) },
        { label: t('sidebar.backupDatabase'), icon: <FiArchive />, onClick: () => setDbTool({ type: 'backup', db, scope: 'database' }) },
        ...(STANDALONE ? [{ label: t('common.syncStructure'), icon: <FiRefreshCw />, onClick: () => setDbTool({ type: 'sync', db }) }] : []),
        ...(flat && capabilities?.createTable
          ? [{ label: t('sidebar.createTable'), icon: <RiTableView />, onClick: () => setCreateTableModal({ db, schema: (schemasByDb[db] || [])[0] || '' }) }]
          : []),
        ...(!flat && capabilities?.createSchema
          ? [
              {
                label: t('sidebar.createSchema'),
                icon: <RiArchiveDrawerLine />,
                onClick: () =>
                  setNameModal({
                    title: t('sidebar.createSchema'),
                    onSubmit: async (name) => {
                      await api.createSchema(connId, db, name)
                      await refreshSchemas(db)
                    },
                  }),
              },
            ]
          : []),
        ...(capabilities?.dropDatabase ? [{ separator: true }, { label: t('sidebar.dropDatabase'), icon: <FiTrash2 />, danger: true, onClick: () => dropDatabase(db) }] : []),
      ],
    })
  }

  const openSchemaMenu = (e, db, schema) => {
    e.preventDefault()
    if (embedded) return
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: t('common.erDiagram'), icon: <FiShare2 />, onClick: () => setDbTool({ type: 'er', db, schema }) },
        { label: t('sidebar.backupSchema'), icon: <FiArchive />, onClick: () => setDbTool({ type: 'backup', db, schema, scope: 'schema' }) },
        ...(capabilities?.createTable
          ? [{ label: t('sidebar.createTable'), icon: <RiTableView />, onClick: () => setCreateTableModal({ db, schema }) }]
          : []),
        ...(capabilities?.dropSchema ? [{ separator: true }, { label: t('sidebar.dropSchema'), icon: <FiTrash2 />, danger: true, onClick: () => dropSchema(db, schema) }] : []),
      ],
    })
  }

  const openTableMenu = (e, db, schema, table) => {
    e.preventDefault()
    if (embedded) return
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: t('sidebar.openTable'), icon: <RiTableView />, onClick: () => onTableOpen({ connId, db, schema, table }) },
        {
          label: t('sidebar.importCsvToTable'),
          icon: <FiUpload />,
          onClick: () => {
            setImportTable({ db, schema, table })
            setDbTool({ type: 'import', db })
          },
        },
        { label: t('sidebar.backupTable'), icon: <FiArchive />, onClick: () => setDbTool({ type: 'backup', db, schema, table, scope: 'table' }) },
        ...(capabilities?.dropTable
          ? [{ separator: true }, { label: t('sidebar.dropTable'), icon: <FiTrash2 />, danger: true, onClick: () => dropTable(db, schema, table) }]
          : []),
      ],
    })
  }

  return (
    <div id="conn-sb">
      {!embedded && (
        <>
          <button className="btn btn-primary sb-new" onClick={() => setModalOpen(true)}>
            <FiPlus size={14} aria-hidden="true" /> {t('sidebar.newConnection')}
          </button>
          <div className="sb-section-title">{t('sidebar.connectionsTitle')}</div>
        </>
      )}
      <div className="sb-list">
        {connections.length === 0 && <div className="sb-empty">{t('sidebar.noConnections')}</div>}
        {connections.map((c) => {
          const nt = normalizeType(c.dbType)
          const open = activeId === c.id
          const connecting = connectingId === c.id
          const isConnected = !!embedded || !!connectedConns[c.id] // backend connection alive, regardless of tree expansion
          const showTree = open && connId != null && !connecting
          return (
            <div key={c.id}>
              <div className={`sb-conn${open ? ' open' : ''}`} onClick={() => openConnection(c)} onContextMenu={(e) => openConnectionMenu(e, c)}>
                <span className="sb-chevron">
                  {connecting ? <FiLoader size={12} className="spin" /> : open ? <FiChevronDown size={12} /> : <FiChevronRight size={12} />}
                </span>
                <span className="sb-conn-icon" style={{ color: TYPE_COLOR[nt] || 'var(--accent)' }}>
                  <EngineIcon type={nt} size={14} />
                </span>
                <span className="sb-conn-name" title={embedded ? c.name : undefined}>{c.name}</span>
                {isConnected && <FiCircle fill="currentColor" className="sb-conn-status-dot" title={t('common.connected')} />}
                {!embedded && (
                  <span
                    className="sb-conn-del"
                    onClick={(e) => {
                      e.stopPropagation()
                      deleteConnection(c)
                    }}
                  >
                    <FiTrash2 title={t('sidebar.deleteConnection')} />
                  </span>
                )}
              </div>
              {showTree && (
                <div className="sb-tree">
                  {databases.map((db) => {
                    const dbOpen = expandedDb === db
                    const schemas = schemasByDb[db] || []
                    const flat = !SCHEMA_ENGINES.has(nt)
                    const flatKey = `${db}|${schemas[0] || ''}`
                    return (
                      <div key={db}>
                        <div
                          className="sb-node l1"
                          onClick={() => (dbOpen ? setExpandedDb(null) : expandDb(connId, nt, db))}
                          onContextMenu={(e) => openDatabaseMenu(e, db, flat)}
                        >
                          <span className="sb-chevron">
                            {loadingKey === db ? (
                              <FiLoader size={12} className="spin" />
                            ) : dbOpen ? (
                              <FiChevronDown size={12} />
                            ) : (
                              <FiChevronRight size={12} />
                            )}
                          </span>
                          <span className="sb-node-icon">
                            <RiDatabase2Line size={13} />
                          </span>
                          <span className="sb-node-label">{db}</span>
                        </div>
                        {dbOpen && flat && (
                          <div>
                            {(tablesByKey[flatKey] || []).map((t) => (
                              <div
                                key={t}
                                className={`sb-node l2 table${selected === `${db}|${schemas[0] || ''}|${t}` ? ' active' : ''}`}
                                onClick={() => selectTable(db, schemas[0] || '', t)}
                                onDoubleClick={() => onTableOpen({ connId, db, schema: schemas[0] || '', table: t })}
                                onContextMenu={(e) => openTableMenu(e, db, schemas[0] || '', t)}
                              >
                                <span className="sb-node-icon">
                                  <RiTableView size={13} />
                                </span>
                                <span className="sb-node-label">{t}</span>
                              </div>
                            ))}
                          </div>
                        )}
                        {dbOpen &&
                          !flat &&
                          schemas.map((sch) => {
                            const schKey = `${db}|${sch}`
                            const schOpen = expandedSchema === schKey
                            return (
                              <div key={sch}>
                                <div
                                  className="sb-node l2"
                                  onClick={() => toggleSchema(db, sch)}
                                  onContextMenu={(e) => openSchemaMenu(e, db, sch)}
                                >
                                  <span className="sb-chevron">
                                    {loadingKey === schKey ? (
                                      <FiLoader size={12} className="spin" />
                                    ) : schOpen ? (
                                      <FiChevronDown size={12} />
                                    ) : (
                                      <FiChevronRight size={12} />
                                    )}
                                  </span>
                                  <span className="sb-node-icon">
                                    <RiArchiveDrawerLine size={13} />
                                  </span>
                                  <span className="sb-node-label">{sch}</span>
                                </div>
                                {schOpen &&
                                  (tablesByKey[schKey] || []).map((t) => (
                                    <div
                                      key={t}
                                      className={`sb-node l3 table${selected === `${db}|${sch}|${t}` ? ' active' : ''}`}
                                      onClick={() => selectTable(db, sch, t)}
                                      onDoubleClick={() => onTableOpen({ connId, db, schema: sch, table: t })}
                                      onContextMenu={(e) => openTableMenu(e, db, sch, t)}
                                    >
                                      <span className="sb-node-icon">
                                        <RiTableView size={13} />
                                      </span>
                                      <span className="sb-node-label">{t}</span>
                                    </div>
                                  ))}
                              </div>
                            )
                          })}
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          )
        })}
      </div>

      {ctxMenu && <ContextMenu x={ctxMenu.x} y={ctxMenu.y} items={ctxMenu.items} onClose={() => setCtxMenu(null)} />}
      {connectError && <ErrorModal message={connectError} onClose={() => setConnectError(null)} />}

      {modalOpen && (
        <ConnectionModal
          onClose={() => setModalOpen(false)}
          onSaved={() => {
            setModalOpen(false)
            loadConnections()
          }}
        />
      )}
      {editingConn && (
        <ConnectionModal
          initial={editingConn}
          onClose={() => setEditingConn(null)}
          onSaved={() => {
            setEditingConn(null)
            loadConnections()
          }}
        />
      )}

      {dbTool?.type === 'import' && (
        <ImportCsvModal connId={connId} dbType={dbType} database={dbTool.db} initialTable={importTable} onClose={() => setDbTool(null)} />
      )}
      {dbTool?.type === 'er' && <SchemaDiagram connId={connId} database={dbTool.db} schema={dbTool.schema} onClose={() => setDbTool(null)} />}
      {dbTool?.type === 'backup' && (
        <BackupRestoreModal
          connId={connId}
          dbType={dbType}
          database={dbTool.db}
          schema={dbTool.schema}
          table={dbTool.table}
          scope={dbTool.scope}
          onClose={() => setDbTool(null)}
        />
      )}
      {dbTool?.type === 'sync' && <StructureSyncModal connId={connId} dbType={dbType} database={dbTool.db} onClose={() => setDbTool(null)} />}

      {nameModal && <NamePromptModal title={nameModal.title} onSubmit={nameModal.onSubmit} onClose={() => setNameModal(null)} />}
      {createTableModal && (
        <CreateTableModal
          onSubmit={async (table, columns) => {
            await api.createTable(connId, createTableModal.db, createTableModal.schema, table, columns)
            await refreshTables(createTableModal.db, createTableModal.schema)
          }}
          onClose={() => setCreateTableModal(null)}
        />
      )}

      {obsTool === 'sessions' && <SessionsMonitor connId={connId} onClose={() => setObsTool(null)} />}
      {obsTool === 'stats' && <StatsDashboard connId={connId} onClose={() => setObsTool(null)} />}
    </div>
  )
}
