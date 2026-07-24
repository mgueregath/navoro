import { useEffect, useState } from 'react'
import { api, normalizeType, TYPE_COLOR, KV_ENGINES } from '../api'
import ConnectionModal from './ConnectionModal'
import Logo from './Logo'

export default function Sidebar({ onWorkspaceOpen, onTableSelect, onTableOpen }) {
  const [connections, setConnections] = useState([])
  const [activeId, setActiveId] = useState(null)
  const [modalOpen, setModalOpen] = useState(false)

  // Tree state for the single currently-expanded connection.
  const [connId, setConnId] = useState(null) // core.Manager connection id
  const [databases, setDatabases] = useState([])
  const [expandedDb, setExpandedDb] = useState(null)
  const [schemasByDb, setSchemasByDb] = useState({})
  const [expandedSchema, setExpandedSchema] = useState(null)
  const [tablesByKey, setTablesByKey] = useState({})
  const [selected, setSelected] = useState(null) // "db|schema|table"

  const loadConnections = () => api.listConnections().then(setConnections).catch(() => {})
  useEffect(() => {
    loadConnections()
  }, [])

  const resetTree = () => {
    setConnId(null)
    setDatabases([])
    setExpandedDb(null)
    setSchemasByDb({})
    setExpandedSchema(null)
    setTablesByKey({})
    setSelected(null)
  }

  const openConnection = async (conn) => {
    if (activeId === conn.id) {
      setActiveId(null)
      resetTree()
      return
    }
    setActiveId(conn.id)
    resetTree()
    try {
      const { connId: id } = await api.openConnection(conn.id)
      setConnId(id)
      const nt = normalizeType(conn.dbType)
      onWorkspaceOpen({ connId: id, dbType: nt, label: conn.name })
      // Key-value engines (Redis) have no database→schema→table tree — the
      // main-area KeyBrowser handles its own database/key listing instead.
      if (KV_ENGINES.has(nt)) return
      const dbs = await api.databases(id)
      setDatabases(dbs || [])
      if ((dbs || []).length === 1) {
        await toggleDb(id, dbs[0])
      }
    } catch (e) {
      alert(String(e.message || e))
      setActiveId(null)
    }
  }

  const toggleDb = async (id, db) => {
    if (expandedDb === db) {
      setExpandedDb(null)
      return
    }
    setExpandedDb(db)
    if (!schemasByDb[db]) {
      const schemas = (await api.schemas(id, db)) || []
      setSchemasByDb((s) => ({ ...s, [db]: schemas }))
      // Collapse the schema level when there's only one (e.g. Postgres'
      // "public", or MySQL/SQLite where the database itself is the schema).
      if (schemas.length <= 1) {
        const schema = schemas[0] || ''
        const tables = (await api.tables(id, db, schema)) || []
        setTablesByKey((t) => ({ ...t, [`${db}|${schema}`]: tables }))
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
      const tables = (await api.tables(connId, db, schema)) || []
      setTablesByKey((t) => ({ ...t, [key]: tables }))
    }
  }

  const selectTable = (db, schema, table) => {
    setSelected(`${db}|${schema}|${table}`)
    onTableSelect({ connId, db, schema, table })
  }

  return (
    <div id="conn-sb">
      <div className="sb-brand">
        <Logo size={20} />
      </div>
      <button className="btn btn-primary sb-new" onClick={() => setModalOpen(true)}>
        + Nueva conexión
      </button>
      <div className="sb-section-title">Conexiones</div>
      <div className="sb-list">
        {connections.length === 0 && <div className="sb-empty">Sin conexiones guardadas</div>}
        {connections.map((c) => {
          const nt = normalizeType(c.dbType)
          const open = activeId === c.id
          return (
            <div key={c.id}>
              <div className={`sb-conn${open ? ' open' : ''}`} onClick={() => openConnection(c)}>
                <span className="sb-chevron">{open ? '▾' : '▸'}</span>
                <span className="sb-dot" style={{ background: TYPE_COLOR[nt] || 'var(--accent)' }} />
                <span className="sb-conn-name">{c.name}</span>
                <span
                  className="sb-conn-del"
                  onClick={(e) => {
                    e.stopPropagation()
                    if (confirm('¿Eliminar esta conexión?')) api.deleteConnection(c.id).then(loadConnections)
                  }}
                >
                  ✕
                </span>
              </div>
              {open && (
                <div className="sb-tree">
                  {databases.map((db) => {
                    const dbOpen = expandedDb === db
                    const schemas = schemasByDb[db] || []
                    const flat = schemas.length <= 1
                    const flatKey = `${db}|${schemas[0] || ''}`
                    return (
                      <div key={db}>
                        <div className="sb-node l1" onClick={() => toggleDb(connId, db)}>
                          <span className="sb-chevron">{dbOpen ? '▾' : '▸'}</span>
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
                              >
                                <span className="sb-node-icon">▤</span>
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
                                <div className="sb-node l2" onClick={() => toggleSchema(db, sch)}>
                                  <span className="sb-chevron">{schOpen ? '▾' : '▸'}</span>
                                  <span className="sb-node-label">{sch}</span>
                                </div>
                                {schOpen &&
                                  (tablesByKey[schKey] || []).map((t) => (
                                    <div
                                      key={t}
                                      className={`sb-node l3 table${selected === `${db}|${sch}|${t}` ? ' active' : ''}`}
                                      onClick={() => selectTable(db, sch, t)}
                                      onDoubleClick={() => onTableOpen({ connId, db, schema: sch, table: t })}
                                    >
                                      <span className="sb-node-icon">▤</span>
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

      {modalOpen && (
        <ConnectionModal
          onClose={() => setModalOpen(false)}
          onSaved={() => {
            setModalOpen(false)
            loadConnections()
          }}
        />
      )}
    </div>
  )
}
