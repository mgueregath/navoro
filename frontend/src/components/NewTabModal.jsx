import { useEffect, useState } from 'react'
import { api } from '../api'
import Select from './Select'
import { useTranslation } from '../i18n'

// Lets the user pick which (already open) connection a new query tab
// targets, then its database and — only when the engine actually has a
// schema level worth choosing — its schema. Mirrors the tree's own
// "collapse when there's only one schema" rule (Sidebar.jsx toggleDb).
export default function NewTabModal({ connections, defaultConnId, onCreate, onClose }) {
  const { t } = useTranslation()
  const [connId, setConnId] = useState(defaultConnId || connections[0]?.connId || '')
  const [databases, setDatabases] = useState([])
  const [db, setDb] = useState('')
  const [schemas, setSchemas] = useState([])
  const [schema, setSchema] = useState('')
  const [loading, setLoading] = useState(false)

  const conn = connections.find((c) => c.connId === connId)

  useEffect(() => {
    if (!connId) return
    setLoading(true)
    api
      .databases(connId)
      .then((dbs) => {
        setDatabases(dbs || [])
        setDb((dbs || [])[0] || '')
      })
      .finally(() => setLoading(false))
  }, [connId])

  useEffect(() => {
    if (!connId || !db) {
      setSchemas([])
      setSchema('')
      return
    }
    api
      .treeSchemas(connId, db, conn?.dbType)
      .then((s) => {
        setSchemas(s || [])
        setSchema((s || [])[0] || '')
      })
      .catch(() => {
        setSchemas([])
        setSchema('')
      })
  }, [connId, db, conn?.dbType])

  const needsSchemaChoice = schemas.length > 1

  const create = () => {
    if (!conn || !db) return
    onCreate({ conn, db, schema: needsSchemaChoice ? schema : schemas[0] || '' })
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 360 }}>
        <h2 className="font-brand">{t('workspace.newTabTitle')}</h2>

        <label className="label">{t('workspace.newTabConnection')}</label>
        <Select label={t('workspace.newTabConnection')} className="input" value={connId} onChange={setConnId}>
          {connections.map((c) => (
            <option key={c.connId} value={c.connId}>
              {c.label} ({c.dbType})
            </option>
          ))}
        </Select>

        <label className="label">{t('topBar.selectDatabase')}</label>
        <Select label={t('topBar.selectDatabase')} className="input" value={db} onChange={setDb} disabled={loading}>
          {databases.map((d) => (
            <option key={d} value={d}>
              {d}
            </option>
          ))}
        </Select>

        {needsSchemaChoice && (
          <>
            <label className="label">{t('workspace.newTabSchema')}</label>
            <Select label={t('workspace.newTabSchema')} className="input" value={schema} onChange={setSchema}>
              {schemas.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </Select>
          </>
        )}

        <div style={{ display: 'flex', gap: 8, marginTop: 6 }}>
          <button className="btn btn-primary" style={{ flex: 1 }} disabled={!conn || !db} onClick={create}>
            {t('common.create')}
          </button>
          <button className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
        </div>
      </div>
    </div>
  )
}
