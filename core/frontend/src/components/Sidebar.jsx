import { useEffect, useState } from 'react'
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
} from 'react-icons/fi'
import { TbDatabase, TbSchema, TbTable } from 'react-icons/tb'
import { api, normalizeType, TYPE_COLOR, KV_ENGINES, STANDALONE } from '../api'
import { useTranslation } from '../i18n'
import ConnectionModal from './ConnectionModal'
import ContextMenu from './ContextMenu'
import ErrorModal from './ErrorModal'
import ImportCsvModal from './ImportCsvModal'
import SchemaDiagram from './SchemaDiagram'
import BackupRestoreModal from './BackupRestoreModal'
import StructureSyncModal from './StructureSyncModal'
import EngineIcon from '../engineIcons'
import Logo from './Logo'

export default function Sidebar({ onWorkspaceOpen, onTableSelect, onTableOpen, onConnectionOpened, onConnectionClosed }) {
  const { t } = useTranslation()
  const [connections, setConnections] = useState([])
  const [activeId, setActiveId] = useState(null)
  const [connectingId, setConnectingId] = useState(null) // connection currently being dialed
  const [connectError, setConnectError] = useState(null) // string | null
  const [modalOpen, setModalOpen] = useState(false)
  const [editingConn, setEditingConn] = useState(null)

  // Tree state for the single currently-expanded connection.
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
  const [dbTool, setDbTool] = useState(null) // {type: 'import'|'er'|'backup'|'sync', db}
  const [importTable, setImportTable] = useState(null) // {db, schema, table} — prefilled target for the import modal

  const loadConnections = () => api.listConnections().then(setConnections).catch(() => {})
  useEffect(() => {
    loadConnections()
  }, [])

  const resetTree = () => {
    setConnId(null)
    setDbType(null)
    setDatabases([])
    setExpandedDb(null)
    setSchemasByDb({})
    setExpandedSchema(null)
    setTablesByKey({})
    setSelected(null)
  }

  const openConnection = async (conn) => {
    if (activeId === conn.id) {
      // Toggling an already-open connection off actually disconnects it
      // (rather than just hiding its tree), so it stops appearing in the
      // "new tab" connection picker and its backend resources are freed.
      if (connId) {
        api.disconnect(connId).catch(() => {})
        onConnectionClosed?.(connId)
      }
      setActiveId(null)
      resetTree()
      return
    }
    setActiveId(conn.id)
    resetTree()
    setConnectingId(conn.id)
    try {
      const { connId: id } = await api.openConnection(conn.id)
      setConnId(id)
      const nt = normalizeType(conn.dbType)
      setDbType(nt)
      onWorkspaceOpen({ connId: id, dbType: nt, label: conn.name })
      onConnectionOpened?.({ connId: id, dbType: nt, label: conn.name })
      // Key-value engines (Redis) have no database→schema→table tree — the
      // main-area KeyBrowser handles its own database/key listing instead.
      if (!KV_ENGINES.has(nt)) {
        const dbs = await api.databases(id)
        setDatabases(dbs || [])
        if ((dbs || []).length === 1) {
          await toggleDb(id, dbs[0])
        }
      }
    } catch (e) {
      setConnectError(t('sidebar.connectError', { name: conn.name, message: String(e.message || e) }))
      setActiveId(null)
    } finally {
      setConnectingId(null)
    }
  }

  const toggleDb = async (id, db) => {
    if (expandedDb === db) {
      setExpandedDb(null)
      return
    }
    setExpandedDb(db)
    if (!schemasByDb[db]) {
      setLoadingKey(db)
      try {
        const schemas = (await api.schemas(id, db)) || []
        setSchemasByDb((s) => ({ ...s, [db]: schemas }))
        // Collapse the schema level when there's only one (e.g. Postgres'
        // "public", or MySQL/SQLite where the database itself is the schema).
        if (schemas.length <= 1) {
          const schema = schemas[0] || ''
          const tables = (await api.tables(id, db, schema)) || []
          setTablesByKey((t) => ({ ...t, [`${db}|${schema}`]: tables }))
        }
      } finally {
        setLoadingKey(null)
      }
    }
  }

  const toggleSchema = async (db, schema) => {
    const key = `${db}|${schema}`
    if (expandedSchema === key) {
      setExpandedSchema(null)
      return
    }
    setExpandedSchema(key)
    if (!tablesByKey[key]) {
      setLoadingKey(key)
      try {
        const tables = (await api.tables(connId, db, schema)) || []
        setTablesByKey((t) => ({ ...t, [key]: tables }))
      } finally {
        setLoadingKey(null)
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
    if (activeId === conn.id && connId) {
      api.disconnect(connId).catch(() => {})
      onConnectionClosed?.(connId)
      setActiveId(null)
      resetTree()
    }
    api.deleteConnection(conn.id).then(loadConnections)
  }

  const openConnectionMenu = (e, conn) => {
    e.preventDefault()
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: activeId === conn.id ? t('common.disconnect') : t('common.connect'), icon: <FiLogOut />, onClick: () => openConnection(conn) },
        { label: t('common.testConnection'), icon: <FiZap />, onClick: () => testConnection(conn) },
        { label: t('sidebar.editConnection'), icon: <FiEdit2 />, onClick: () => setEditingConn(conn) },
        { separator: true },
        { label: t('sidebar.deleteConnection'), icon: <FiTrash2 />, danger: true, onClick: () => deleteConnection(conn) },
      ],
    })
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
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        ...(flat ? [{ label: t('common.erDiagram'), icon: <FiShare2 />, onClick: () => setDbTool({ type: 'er', db, schema: '' }) }] : []),
        { label: t('sidebar.importCsvEllipsis'), icon: <FiUpload />, onClick: () => (setImportTable(null), setDbTool({ type: 'import', db })) },
        { label: t('common.backupRestore'), icon: <FiArchive />, onClick: () => setDbTool({ type: 'backup', db }) },
        ...(STANDALONE ? [{ label: t('common.syncStructure'), icon: <FiRefreshCw />, onClick: () => setDbTool({ type: 'sync', db }) }] : []),
      ],
    })
  }

  const openSchemaMenu = (e, db, schema) => {
    e.preventDefault()
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [{ label: t('common.erDiagram'), icon: <FiShare2 />, onClick: () => setDbTool({ type: 'er', db, schema }) }],
    })
  }

  const openTableMenu = (e, db, schema, table) => {
    e.preventDefault()
    e.stopPropagation()
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        { label: t('sidebar.openTable'), icon: <TbTable />, onClick: () => onTableOpen({ connId, db, schema, table }) },
        {
          label: t('sidebar.importCsvToTable'),
          icon: <FiUpload />,
          onClick: () => {
            setImportTable({ db, schema, table })
            setDbTool({ type: 'import', db })
          },
        },
      ],
    })
  }

  return (
    <div id="conn-sb">
      <div className="sb-brand">
        <Logo size={20} />
      </div>
      <button className="btn btn-primary sb-new" onClick={() => setModalOpen(true)}>
        {t('sidebar.newConnection')}
      </button>
      <div className="sb-section-title">{t('sidebar.connectionsTitle')}</div>
      <div className="sb-list">
        {connections.length === 0 && <div className="sb-empty">{t('sidebar.noConnections')}</div>}
        {connections.map((c) => {
          const nt = normalizeType(c.dbType)
          const open = activeId === c.id
          const connecting = connectingId === c.id
          const connected = open && connId != null && !connecting
          return (
            <div key={c.id}>
              <div className={`sb-conn${open ? ' open' : ''}`} onClick={() => openConnection(c)} onContextMenu={(e) => openConnectionMenu(e, c)}>
                <span className="sb-chevron">
                  {connecting ? <FiLoader size={12} className="spin" /> : open ? <FiChevronDown size={12} /> : <FiChevronRight size={12} />}
                </span>
                <span className="sb-conn-icon" style={{ color: TYPE_COLOR[nt] || 'var(--accent)' }}>
                  <EngineIcon type={nt} size={14} />
                </span>
                <span className="sb-conn-name">{c.name}</span>
                {connected && <span className="sb-conn-status-dot" title={t('common.connect')} />}
                <span
                  className="sb-conn-del"
                  onClick={(e) => {
                    e.stopPropagation()
                    deleteConnection(c)
                  }}
                >
                  ✕
                </span>
              </div>
              {connected && (
                <div className="sb-tree">
                  {databases.map((db) => {
                    const dbOpen = expandedDb === db
                    const schemas = schemasByDb[db] || []
                    const flat = schemas.length <= 1
                    const flatKey = `${db}|${schemas[0] || ''}`
                    return (
                      <div key={db}>
                        <div className="sb-node l1" onClick={() => toggleDb(connId, db)} onContextMenu={(e) => openDatabaseMenu(e, db, flat)}>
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
                            <TbDatabase size={13} />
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
                                  <TbTable size={13} />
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
                                    <TbSchema size={13} />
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
                                        <TbTable size={13} />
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
      {dbTool?.type === 'backup' && <BackupRestoreModal connId={connId} dbType={dbType} database={dbTool.db} onClose={() => setDbTool(null)} />}
      {dbTool?.type === 'sync' && <StructureSyncModal connId={connId} dbType={dbType} database={dbTool.db} onClose={() => setDbTool(null)} />}
    </div>
  )
}
