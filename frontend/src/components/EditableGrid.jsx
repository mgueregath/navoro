import { useState } from 'react'
import { FiEdit2, FiTrash2, FiCheck, FiX, FiPlus } from 'react-icons/fi'
import { api } from '../api'
import { buildUpdateSQL, buildInsertSQL, buildDeleteSQL } from '../sql'
import { useTranslation } from '../i18n'
import { useColumnWidths } from '../hooks/useColumnWidths'
import SortableTh from './SortableTh'

// Renders the same tabular result as ResultsPanel's plain grid, but backed
// by a concrete table (editable.tableCtx) with a known primary key
// (editable.columns), so cells can be edited/added/deleted inline instead
// of requiring the user to hand-write UPDATE/INSERT/DELETE statements.
// sortState/onSort come from Workspace: sorting rewrites and re-runs the
// query (see sql.js applyOrderBy) rather than reordering rows in memory,
// since the query is often LIMIT-capped.
export default function EditableGrid({ result, editable, sortState, onSort }) {
  const { t } = useTranslation()
  const { connId, dbType, tableCtx, columns, onMutated } = editable
  const pkCols = columns.filter((c) => c.key === 'PK').map((c) => c.name)
  const [editingRow, setEditingRow] = useState(null) // row index
  const [draft, setDraft] = useState({})
  const [adding, setAdding] = useState(false)
  const [newRow, setNewRow] = useState({})
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const cols = result.columns || []
  const rows = result.rows || []
  const { getWidth, startResize } = useColumnWidths()

  const rowValues = (row) => Object.fromEntries(cols.map((c, i) => [c, row[i]]))

  const startEdit = (i) => {
    setEditingRow(i)
    setDraft(rowValues(rows[i]))
    setErr('')
  }

  const cancelEdit = () => {
    setEditingRow(null)
    setDraft({})
  }

  const saveEdit = async (i) => {
    const original = rowValues(rows[i])
    const pkValues = Object.fromEntries(pkCols.map((c) => [c, original[c]]))
    const changed = Object.fromEntries(Object.entries(draft).filter(([k, v]) => original[k] !== v))
    if (Object.keys(changed).length === 0) {
      cancelEdit()
      return
    }
    setBusy(true)
    setErr('')
    try {
      const sql = buildUpdateSQL(dbType, tableCtx.schema, tableCtx.table, pkCols, pkValues, changed)
      const res = await api.query(connId, tableCtx.db, sql)
      if (res.error) throw new Error(res.error)
      cancelEdit()
      onMutated()
    } catch (e) {
      setErr(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  const deleteRow = async (i) => {
    if (!window.confirm(t('editableGrid.confirmDeleteRow'))) return
    const pkValues = Object.fromEntries(pkCols.map((c) => [c, rowValues(rows[i])[c]]))
    setBusy(true)
    setErr('')
    try {
      const sql = buildDeleteSQL(dbType, tableCtx.schema, tableCtx.table, pkCols, pkValues)
      const res = await api.query(connId, tableCtx.db, sql)
      if (res.error) throw new Error(res.error)
      onMutated()
    } catch (e) {
      setErr(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  const saveNewRow = async () => {
    const values = Object.fromEntries(Object.entries(newRow).filter(([, v]) => v !== undefined && v !== ''))
    setBusy(true)
    setErr('')
    try {
      const sql = buildInsertSQL(dbType, tableCtx.schema, tableCtx.table, values)
      const res = await api.query(connId, tableCtx.db, sql)
      if (res.error) throw new Error(res.error)
      setAdding(false)
      setNewRow({})
      onMutated()
    } catch (e) {
      setErr(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      {pkCols.length === 0 && <div className="empty-hint small">{t('editableGrid.noPkWarning')}</div>}
      {err && <div className="error-text">{err}</div>}
      <table className="grid grid--resizable">
        <thead>
          <tr>
            {cols.map((c) => (
              <SortableTh key={c} col={c} width={getWidth(c)} sort={sortState} onSort={onSort} onResizeStart={startResize(c)} />
            ))}
            {pkCols.length > 0 && <th style={{ width: 90 }}>{t('common.actions')}</th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {cols.map((c, j) =>
                editingRow === i ? (
                  <td key={c}>
                    <input
                      className="grid-cell-input"
                      value={draft[c] ?? ''}
                      onChange={(e) => setDraft((d) => ({ ...d, [c]: e.target.value }))}
                    />
                  </td>
                ) : (
                  <td key={c}>{row[j] === '' || row[j] === null ? <span className="null-val">{t('common.null')}</span> : String(row[j])}</td>
                ),
              )}
              {pkCols.length > 0 && (
                <td className="grid-actions">
                  {editingRow === i ? (
                    <>
                      <button className="grid-action-btn" title={t('common.save')} disabled={busy} onClick={() => saveEdit(i)}>
                        <FiCheck size={12} />
                      </button>
                      <button className="grid-action-btn" title={t('common.cancel')} disabled={busy} onClick={cancelEdit}>
                        <FiX size={12} />
                      </button>
                    </>
                  ) : (
                    <>
                      <button className="grid-action-btn" title={t('common.edit')} disabled={busy || adding} onClick={() => startEdit(i)}>
                        <FiEdit2 size={12} />
                      </button>
                      <button className="grid-action-btn" title={t('common.delete')} disabled={busy || adding} onClick={() => deleteRow(i)}>
                        <FiTrash2 size={12} />
                      </button>
                    </>
                  )}
                </td>
              )}
            </tr>
          ))}
          {adding && (
            <tr>
              {cols.map((c) => (
                <td key={c}>
                  <input
                    className="grid-cell-input"
                    placeholder={c}
                    value={newRow[c] ?? ''}
                    onChange={(e) => setNewRow((d) => ({ ...d, [c]: e.target.value }))}
                  />
                </td>
              ))}
              <td className="grid-actions">
                <button className="grid-action-btn" title={t('common.save')} disabled={busy} onClick={saveNewRow}>
                  <FiCheck size={12} />
                </button>
                <button
                  className="grid-action-btn"
                  title={t('common.cancel')}
                  disabled={busy}
                  onClick={() => {
                    setAdding(false)
                    setNewRow({})
                  }}
                >
                  <FiX size={12} />
                </button>
              </td>
            </tr>
          )}
        </tbody>
      </table>
      {pkCols.length > 0 && !adding && (
        <button className="btn btn-icon" style={{ marginTop: 8 }} onClick={() => setAdding(true)}>
          <FiPlus size={12} /> {t('editableGrid.addRow')}
        </button>
      )}
    </div>
  )
}
