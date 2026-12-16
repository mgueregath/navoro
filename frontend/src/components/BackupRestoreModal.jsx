import { useState } from 'react'
import { api } from '../api'
import { downloadBlob } from '../sql'
import { useTranslation } from '../i18n'

// Logical backup/restore (not a native pg_dump/mysqldump-style binary
// format — see docs/roadmap.md #6 for why): a portable script generated and
// replayed server-side (core/ddlapi.go's Backup/Restore for relational/CQL
// engines — CREATE TABLE + INSERT — or core/kvddlapi.go's KVBackup/KVRestore
// for key-value engines — NDJSON, one exported key per line).
//
// scope: 'database' | 'schema' | 'table' (ignored for isKV). schema/table
// are only meaningful together with the matching scope.
export default function BackupRestoreModal({ connId, dbType, database, schema, table, scope = 'database', isKV = false, onClose }) {
  const { t } = useTranslation()
  const [mode, setMode] = useState('backup')
  const [busy, setBusy] = useState(false)
  const [log, setLog] = useState([])
  const [file, setFile] = useState(null)

  const scopeLabel = isKV
    ? database
    : scope === 'table'
      ? table
      : scope === 'schema'
        ? schema
        : database
  const ext = isKV ? 'ndjson' : 'sql'

  const runBackup = async () => {
    setBusy(true)
    setLog([])
    try {
      const script = isKV ? await api.kvBackup(connId, database) : await api.backup(connId, database, schema, table, scope)
      downloadBlob(`${scopeLabel}-backup-${new Date().toISOString().slice(0, 10)}.${ext}`, script.script || '', isKV ? 'application/x-ndjson' : 'application/sql')
      setLog((l) => [...l, isKV ? t('backupRestore.backupCompleteKV') : t('backupRestore.backupComplete', { count: '' })])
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
      if (isKV) {
        await api.kvRestore(connId, database, text)
        setLog((l) => [...l, t('backupRestore.restoreCompleteKV')])
      } else {
        await api.restore(connId, database, text)
        setLog((l) => [...l, t('backupRestore.restoreComplete', { count: '', errors: 0 })])
      }
    } catch (e) {
      setLog((l) => [...l, t('common.errorPrefix', { message: String(e.message || e) })])
    } finally {
      setBusy(false)
    }
  }

  const descriptionKey = isKV
    ? 'backupRestore.backupDescriptionKV'
    : scope === 'table'
      ? 'backupRestore.backupDescriptionTable'
      : scope === 'schema'
        ? 'backupRestore.backupDescriptionSchema'
        : 'backupRestore.backupDescription'

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 480 }}>
        <h2 className="font-brand">{t('common.backupRestore')}</h2>
        <p>{isKV ? t('backupRestore.subtitleKV') : t('backupRestore.subtitle')}</p>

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
            <p style={{ marginTop: -8 }}>{t(descriptionKey, { database, schema, table })}</p>
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy} onClick={runBackup}>
              {busy ? t('backupRestore.generating') : t('backupRestore.generateButton')}
            </button>
          </>
        )}

        {mode === 'restore' && (
          <>
            <label className="label">{isKV ? t('backupRestore.ndjsonFile') : t('backupRestore.sqlFile')}</label>
            <input className="input" type="file" accept={isKV ? '.ndjson' : '.sql'} onChange={(e) => setFile(e.target.files?.[0] || null)} />
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy || !file} onClick={runRestore}>
              {busy ? t('backupRestore.restoring') : t('backupRestore.restoreButton')}
            </button>
          </>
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
