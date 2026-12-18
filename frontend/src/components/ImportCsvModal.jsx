import { useEffect, useState } from 'react'
import { FiArrowRight } from 'react-icons/fi'
import { api } from '../api'
import { parseCSV, buildInsertSQL } from '../sql'
import Select from './Select'
import { useTranslation } from '../i18n'

// CSV → table import. Scoped to relational/CQL Driver engines: uses one
// INSERT per row (not multi-row VALUES) for maximum compatibility across
// engines, at the cost of speed for very large files — acceptable given
// this targets ad-hoc data loading, not bulk ETL.
export default function ImportCsvModal({ connId, dbType, database, initialTable, onClose }) {
  const { t } = useTranslation()
  const [tables, setTables] = useState([])
  const [table, setTable] = useState(initialTable?.table || '')
  const [schema, setSchema] = useState(initialTable?.schema || '')
  const [tableColumns, setTableColumns] = useState([])
  const [csvHeader, setCsvHeader] = useState([])
  const [csvRows, setCsvRows] = useState([])
  const [colMap, setColMap] = useState({}) // csvHeader -> tableColumn | ''
  const [progress, setProgress] = useState(null) // {done, total, errors: [{row, message}]}
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api.tables(connId, database, schema).then((t) => setTables(t || []))
  }, [connId, database, schema])

  useEffect(() => {
    if (!table) {
      setTableColumns([])
      return
    }
    api.freshColumns(connId, database, schema, table).then((cols) => setTableColumns(cols || []))
  }, [connId, database, schema, table])

  useEffect(() => {
    if (tableColumns.length === 0 || csvHeader.length === 0) return
    const names = tableColumns.map((c) => c.name)
    const auto = {}
    for (const h of csvHeader) {
      const match = names.find((n) => n.toLowerCase() === h.toLowerCase())
      auto[h] = match || ''
    }
    setColMap(auto)
  }, [tableColumns, csvHeader])

  const onFile = async (e) => {
    const file = e.target.files?.[0]
    if (!file) return
    const text = await file.text()
    const rows = parseCSV(text)
    if (rows.length === 0) return
    setCsvHeader(rows[0])
    setCsvRows(rows.slice(1))
    setProgress(null)
  }

  const startImport = async () => {
    setBusy(true)
    const errors = []
    for (let i = 0; i < csvRows.length; i++) {
      const row = csvRows[i]
      const values = {}
      csvHeader.forEach((h, j) => {
        const target = colMap[h]
        if (target) values[target] = row[j]
      })
      if (Object.keys(values).length === 0) continue
      try {
        const sql = buildInsertSQL(dbType, schema, table, values)
        const res = await api.query(connId, database, sql)
        if (res.error) throw new Error(res.error)
      } catch (e) {
        errors.push({ row: i + 2, message: String(e.message || e) }) // +2: header + 1-indexed
      }
      setProgress({ done: i + 1, total: csvRows.length, errors })
    }
    setBusy(false)
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 560 }}>
        <h2 className="font-brand">{t('importModal.title')}</h2>
        <p>{t('importModal.subtitle')}</p>

        <label className="label">{t('importModal.targetTable')}</label>
        <input
          className="input"
          list="import-tables"
          value={table}
          onChange={(e) => setTable(e.target.value)}
          placeholder={t('importModal.tableNamePlaceholder')}
        />
        <datalist id="import-tables">
          {tables.map((tbl) => (
            <option key={tbl} value={tbl} />
          ))}
        </datalist>

        <label className="label">{t('importModal.schemaOptional')}</label>
        <input className="input" value={schema} onChange={(e) => setSchema(e.target.value)} placeholder={t('importModal.schemaPlaceholder')} />

        <label className="label">{t('importModal.csvFile')}</label>
        <input className="input" type="file" accept=".csv,text/csv" onChange={onFile} />

        {csvHeader.length > 0 && tableColumns.length > 0 && (
          <>
            <div className="details-section-title">{t('importModal.columnMapping')}</div>
            {csvHeader.map((h) => (
              <div key={h} className="import-map-row">
                <span className="font-mono">{h}</span>
                <FiArrowRight aria-hidden="true" />
                <Select label={h} className="input" value={colMap[h] || ''} onChange={(value) => setColMap((m) => ({ ...m, [h]: value }))}>
                  <option value="">{t('importModal.ignoreOption')}</option>
                  {tableColumns.map((c) => (
                    <option key={c.name} value={c.name}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </div>
            ))}

            <div className="details-section-title">{t('importModal.preview', { count: csvRows.length })}</div>
            <div style={{ overflowX: 'auto' }}>
              <table className="grid">
                <thead>
                  <tr>
                    {csvHeader.map((h) => (
                      <th key={h}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {csvRows.slice(0, 5).map((row, i) => (
                    <tr key={i}>
                      {row.map((v, j) => (
                        <td key={j}>{v}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}

        {progress && (
          <div className="empty-hint small" style={{ marginTop: 10 }}>
            {t('importModal.progress', { done: progress.done, total: progress.total, errors: progress.errors.length })}
            {progress.errors.slice(0, 5).map((e) => (
              <div key={e.row} className="error-text">
                {t('importModal.rowError', { row: e.row, message: e.message })}
              </div>
            ))}
          </div>
        )}

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn btn-primary" style={{ flex: 1 }} disabled={busy || !table || csvRows.length === 0} onClick={startImport}>
            {busy ? t('importModal.importing') : t('importModal.importButton', { count: csvRows.length || '' })}
          </button>
          <button className="btn" onClick={onClose}>
            {t('common.close')}
          </button>
        </div>
      </div>
    </div>
  )
}
