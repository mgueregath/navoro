import { useState } from 'react'
import { FiPlus, FiX } from 'react-icons/fi'
import { useTranslation } from '../i18n'

let nextRowId = 1
const blankColumn = () => ({ id: nextRowId++, name: '', type: '', nullable: true, primaryKey: false })

// Simple column editor for creating a new table: add/remove rows, each with
// a free-text type (the target engine's own vocabulary — text/varchar/int/
// etc. — validated only client-side for non-emptiness, the backend DDL
// builder does the rest).
export default function CreateTableModal({ onSubmit, onClose }) {
  const { t } = useTranslation()
  const [tableName, setTableName] = useState('')
  const [columns, setColumns] = useState([blankColumn()])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)

  const updateColumn = (id, patch) => setColumns((cols) => cols.map((c) => (c.id === id ? { ...c, ...patch } : c)))
  const addColumn = () => setColumns((cols) => [...cols, blankColumn()])
  const removeColumn = (id) => setColumns((cols) => cols.filter((c) => c.id !== id))

  const submit = async () => {
    const name = tableName.trim()
    const valid = columns.filter((c) => c.name.trim() && c.type.trim())
    if (!name || valid.length === 0) {
      setError(t('createTable.needsOneColumn'))
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onSubmit(
        name,
        valid.map((c) => ({ name: c.name.trim(), type: c.type.trim(), nullable: c.nullable, primaryKey: c.primaryKey, default: '' })),
      )
      onClose()
    } catch (e) {
      setError(t('createTable.createError', { message: String(e.message || e) }))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 560 }}>
        <h2 className="font-brand">{t('createTable.title')}</h2>
        <label className="label">{t('createTable.tableName')}</label>
        <input className="input" autoFocus value={tableName} onChange={(e) => setTableName(e.target.value)} />

        <label className="label" style={{ marginTop: 12 }}>
          {t('createTable.columns')}
        </label>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 6, maxHeight: 260, overflowY: 'auto' }}>
          {columns.map((c) => (
            <div key={c.id} style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
              <input
                className="input"
                style={{ flex: 2 }}
                placeholder={t('createTable.columnName')}
                value={c.name}
                onChange={(e) => updateColumn(c.id, { name: e.target.value })}
              />
              <input
                className="input"
                style={{ flex: 2 }}
                placeholder={t('createTable.columnType')}
                value={c.type}
                onChange={(e) => updateColumn(c.id, { type: e.target.value })}
              />
              <label style={{ display: 'flex', alignItems: 'center', gap: 4, fontSize: 12, whiteSpace: 'nowrap' }}>
                <input type="checkbox" checked={c.nullable} onChange={(e) => updateColumn(c.id, { nullable: e.target.checked })} />
                {t('createTable.nullable')}
              </label>
              <label style={{ display: 'flex', alignItems: 'center', gap: 4, fontSize: 12, whiteSpace: 'nowrap' }}>
                <input type="checkbox" checked={c.primaryKey} onChange={(e) => updateColumn(c.id, { primaryKey: e.target.checked })} />
                {t('createTable.primaryKey')}
              </label>
              <button
                className="btn"
                style={{ padding: '4px 8px' }}
                title={t('createTable.removeColumn')}
                onClick={() => removeColumn(c.id)}
                disabled={columns.length === 1}
              >
                <FiX size={14} />
              </button>
            </div>
          ))}
        </div>
        <button className="btn" style={{ marginTop: 8, alignSelf: 'flex-start' }} onClick={addColumn}>
          <FiPlus size={14} style={{ marginRight: 4 }} />
          {t('createTable.addColumn')}
        </button>

        {error && (
          <div className="empty-hint small" style={{ marginTop: 10, color: 'var(--danger, #e05252)' }}>
            {error}
          </div>
        )}

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn" style={{ flex: 1 }} onClick={onClose} disabled={busy}>
            {t('common.cancel')}
          </button>
          <button className="btn btn-primary" style={{ flex: 1 }} onClick={submit} disabled={busy}>
            {busy ? t('createTable.creating') : t('createTable.createButton')}
          </button>
        </div>
      </div>
    </div>
  )
}
