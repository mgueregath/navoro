import { useState } from 'react'
import { api } from '../api'
import { buildInsertSQL, splitStatements, downloadBlob, quoteIdent, qualifiedTable } from '../sql'
import { useTranslation } from '../i18n'

// Logical backup/restore (not a native pg_dump/mysqldump-style binary
// format — see docs/roadmap.md #6 for why): a portable .sql script with
// best-effort CREATE TABLE + full-table INSERTs, generated and replayed
// entirely through the existing generic Query endpoint.
export default function BackupRestoreModal({ connId, dbType, database, onClose }) {
  const { t } = useTranslation()
  const [mode, setMode] = useState('backup')
  const [busy, setBusy] = useState(false)
  const [progress, setProgress] = useState(null)
  const [log, setLog] = useState([])
  const [file, setFile] = useState(null)

  const runBackup = async () => {
    setBusy(true)
    setLog([])
    try {
      const tables = await api.tables(connId, database, '')
      let script = `-- navoro logical backup — ${database} — ${new Date().toISOString()}\n\n`
      for (let i = 0; i < (tables || []).length; i++) {
        const table = tables[i]
        setProgress({ done: i, total: tables.length, label: table })
        const cols = (await api.columns(connId, database, '', table)) || []
        script += `-- Table: ${table}\n`
        script += `CREATE TABLE IF NOT EXISTS ${qualifiedTable(dbType, '', table)} (\n`
        script +=
          cols
            .map((c) => `  ${quoteIdent(dbType, c.name)} ${c.dataType}${c.key === 'PK' ? ' PRIMARY KEY' : ''}`)
            .join(',\n') + '\n'
        script += ');\n\n'

        const data = await api.query(connId, database, `SELECT * FROM ${qualifiedTable(dbType, '', table)}`)
        if (data.error) {
          setLog((l) => [...l, t('backupRestore.tableReadError', { table, error: data.error })])
        } else {
          for (const row of data.rows || []) {
            const values = Object.fromEntries((data.columns || []).map((c, j) => [c, row[j]]))
            script += buildInsertSQL(dbType, '', table, values) + ';\n'
          }
          script += '\n'
        }
      }
      setProgress({ done: tables.length, total: tables.length, label: '' })
      downloadBlob(`${database}-backup-${new Date().toISOString().slice(0, 10)}.sql`, script, 'application/sql')
      setLog((l) => [...l, t('backupRestore.backupComplete', { count: tables.length })])
    } catch (e) {
      setLog((l) => [...l, t('common.errorPrefix', { message: String(e.message || e) })])
    } finally {
      setBusy(false)
    }
  }

  const runRestore = async () => {
    if (!file) return
    setBusy(true)
    setLog([])
    try {
      const text = await file.text()
      const statements = splitStatements(text)
      let errors = 0
      for (let i = 0; i < statements.length; i++) {
        setProgress({ done: i, total: statements.length, label: '' })
        const res = await api.query(connId, database, statements[i])
        if (res.error) {
          errors++
          setLog((l) => [...l, t('backupRestore.statementError', { n: i + 1, message: res.error })].slice(-20))
        }
      }
      setProgress({ done: statements.length, total: statements.length, label: '' })
      setLog((l) => [...l, t('backupRestore.restoreComplete', { count: statements.length, errors })])
    } catch (e) {
      setLog((l) => [...l, t('common.errorPrefix', { message: String(e.message || e) })])
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 480 }}>
        <h2 className="font-brand">{t('common.backupRestore')}</h2>
        <p>{t('backupRestore.subtitle')}</p>

        <div className="results-tabs" style={{ marginBottom: 14 }}>
          <button className={`res-tab${mode === 'backup' ? ' on' : ''}`} onClick={() => setMode('backup')}>
            {t('common.backup')}
          </button>
          <button className={`res-tab${mode === 'restore' ? ' on' : ''}`} onClick={() => setMode('restore')}>
            {t('common.restore')}
          </button>
        </div>

        {mode === 'backup' && (
          <>
            <p style={{ marginTop: -8 }}>{t('backupRestore.backupDescription', { database })}</p>
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy} onClick={runBackup}>
              {busy ? t('backupRestore.generating') : t('backupRestore.generateButton')}
            </button>
          </>
        )}

        {mode === 'restore' && (
          <>
            <label className="label">{t('backupRestore.sqlFile')}</label>
            <input className="input" type="file" accept=".sql" onChange={(e) => setFile(e.target.files?.[0] || null)} />
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy || !file} onClick={runRestore}>
              {busy ? t('backupRestore.restoring') : t('backupRestore.restoreButton')}
            </button>
          </>
        )}

        {progress && (
          <div className="empty-hint small" style={{ marginTop: 10 }}>
            {progress.label
              ? t('backupRestore.progressWithLabel', { done: progress.done, total: progress.total, label: progress.label })
              : t('backupRestore.progressPlain', { done: progress.done, total: progress.total })}
          </div>
        )}
        {log.length > 0 && (
          <div className="empty-hint small" style={{ marginTop: 6, maxHeight: 140, overflowY: 'auto' }}>
            {log.map((l, i) => (
              <div key={i}>{l}</div>
            ))}
          </div>
        )}

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn" style={{ flex: 1 }} onClick={onClose}>
            {t('common.close')}
          </button>
        </div>
      </div>
    </div>
  )
}
