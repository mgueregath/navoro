import { useEffect, useState } from 'react'
import { api, normalizeType } from '../api'
import { qualifiedTable, quoteIdent, splitStatements } from '../sql'
import Select from './Select'
import { useTranslation } from '../i18n'

const MAX_TABLES = 60

// MVP structure diff/sync (docs/roadmap.md #7): compares table/column
// definitions between the current connection (source) and another saved
// connection (target), and generates an ALTER/CREATE script that brings
// the target's structure in line with the source. Row-level data
// sync/conflict resolution is out of scope for this cycle.
export default function StructureSyncModal({ connId, dbType, database, onClose }) {
  const { t } = useTranslation()
  const [connections, setConnections] = useState([])
  const [targetId, setTargetId] = useState('')
  const [targetConnId, setTargetConnId] = useState('')
  const [targetDbType, setTargetDbType] = useState('')
  const [targetDatabases, setTargetDatabases] = useState([])
  const [targetDb, setTargetDb] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [diff, setDiff] = useState(null) // { onlyInSource: [], columnDiffs: [{table, missingCols, extraCols, typeMismatches}] }
  const [script, setScript] = useState('')

  useEffect(() => {
    api.listConnections().then(setConnections).catch(() => {})
    return () => {
      if (targetConnId) api.disconnect(targetConnId).catch(() => {})
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const connectTarget = async () => {
    const conn = connections.find((c) => c.id === targetId)
    if (!conn) return
    setBusy(true)
    setError('')
    try {
      const { connId: id } = await api.openConnection(conn.id)
      setTargetConnId(id)
      setTargetDbType(normalizeType(conn.dbType))
      const dbs = await api.databases(id)
      setTargetDatabases(dbs || [])
      if ((dbs || []).length > 0) setTargetDb(dbs[0])
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  const compare = async () => {
    if (!targetConnId || !targetDb) return
    setBusy(true)
    setError('')
    setDiff(null)
    setScript('')
    try {
      const [sourceTables, targetTables] = await Promise.all([
        api.tables(connId, database, ''),
        api.tables(targetConnId, targetDb, ''),
      ])
      const srcSet = new Set(sourceTables || [])
      const tgtSet = new Set(targetTables || [])
      const onlyInSource = [...srcSet].filter((t) => !tgtSet.has(t))
      const common = [...srcSet].filter((t) => tgtSet.has(t)).slice(0, MAX_TABLES)

      const columnDiffs = []
      let out = `-- sync de estructura: ${database} (origen) -> ${targetDb} (destino)\n\n`

      for (const t of onlyInSource) {
        const cols = await api.freshColumns(connId, database, '', t).catch(() => [])
        out += `-- Tabla faltante en destino: ${t}\n`
        out += `CREATE TABLE IF NOT EXISTS ${qualifiedTable(targetDbType, '', t)} (\n`
        out += cols.map((c) => `  ${quoteIdent(targetDbType, c.name)} ${c.dataType}${c.key === 'PK' ? ' PRIMARY KEY' : ''}`).join(',\n') + '\n'
        out += ');\n\n'
      }

      for (const t of common) {
        const [srcCols, tgtCols] = await Promise.all([
          api.freshColumns(connId, database, '', t).catch(() => []),
          api.freshColumns(targetConnId, targetDb, '', t).catch(() => []),
        ])
        const tgtNames = new Set(tgtCols.map((c) => c.name))
        const missing = srcCols.filter((c) => !tgtNames.has(c.name))
        const srcNames = new Set(srcCols.map((c) => c.name))
        const extra = tgtCols.filter((c) => !srcNames.has(c.name))
        const typeMismatches = srcCols.filter((c) => {
          const t2 = tgtCols.find((x) => x.name === c.name)
          return t2 && t2.dataType !== c.dataType
        })
        if (missing.length || extra.length || typeMismatches.length) {
          columnDiffs.push({ table: t, missing, extra, typeMismatches })
          if (missing.length) {
            out += `-- Tabla ${t}: columnas faltantes en destino\n`
            for (const c of missing) {
              out += `ALTER TABLE ${qualifiedTable(targetDbType, '', t)} ADD COLUMN ${quoteIdent(targetDbType, c.name)} ${c.dataType};\n`
            }
            out += '\n'
          }
          if (extra.length) {
            out += `-- Tabla ${t}: columnas en destino que no existen en origen (no se eliminan automáticamente): ${extra
              .map((c) => c.name)
              .join(', ')}\n\n`
          }
          if (typeMismatches.length) {
            out += `-- Tabla ${t}: columnas con tipo distinto (requiere revisión manual): ${typeMismatches
              .map((c) => c.name)
              .join(', ')}\n\n`
          }
        }
      }

      setDiff({ onlyInSource, columnDiffs, extraTables: [...tgtSet].filter((t) => !srcSet.has(t)) })
      setScript(out)
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  const applyScript = async () => {
    setBusy(true)
    setError('')
    try {
      const statements = splitStatements(script).filter((s) => !s.startsWith('--'))
      let errors = 0
      for (const stmt of statements) {
        const res = await api.query(targetConnId, targetDb, stmt)
        if (res.error) errors++
      }
      setError(errors > 0 ? t('structureSync.applyErrors', { errors }) : t('structureSync.applySuccess'))
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 620 }}>
        <h2 className="font-brand">{t('common.syncStructure')}</h2>
        <p>{t('structureSync.subtitle', { database, dbType })}</p>

        {!targetConnId && (
          <>
            <label className="label">{t('structureSync.targetConnection')}</label>
            <Select label={t('structureSync.targetConnection')} className="input" value={targetId} onChange={setTargetId}>
              <option value="">{t('structureSync.selectPlaceholder')}</option>
              {connections.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} ({c.dbType})
                </option>
              ))}
            </Select>
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy || !targetId} onClick={connectTarget}>
              {busy ? t('app.connecting') : t('common.connect')}
            </button>
          </>
        )}

        {targetConnId && (
          <>
            <label className="label">{t('structureSync.targetDatabase')}</label>
            <Select label={t('structureSync.targetDatabase')} className="input" value={targetDb} onChange={setTargetDb}>
              {targetDatabases.map((d) => (
                <option key={d} value={d}>
                  {d}
                </option>
              ))}
            </Select>
            <button className="btn btn-primary" style={{ width: '100%' }} disabled={busy || !targetDb} onClick={compare}>
              {busy ? t('structureSync.comparing') : t('structureSync.compareButton')}
            </button>
          </>
        )}

        {error && <div className="error-text" style={{ marginTop: 10 }}>{error}</div>}

        {diff && (
          <>
            <div className="details-section-title">{t('structureSync.resultTitle')}</div>
            <div className="empty-hint small">
              {t('structureSync.summary', {
                missing: diff.onlyInSource.length,
                diffs: diff.columnDiffs.length,
                extra: diff.extraTables.length,
              })}
            </div>
            <textarea className="input font-mono" style={{ height: 160, marginTop: 8 }} readOnly value={script} />
            <div style={{ display: 'flex', gap: 8 }}>
              <button
                className="btn"
                onClick={() => {
                  const blob = new Blob([script], { type: 'application/sql' })
                  const a = document.createElement('a')
                  a.href = URL.createObjectURL(blob)
                  a.download = 'sync.sql'
                  a.click()
                }}
              >
                {t('structureSync.downloadScript')}
              </button>
              <button className="btn btn-primary" style={{ flex: 1 }} disabled={busy || !script.trim()} onClick={applyScript}>
                {busy ? t('structureSync.applying') : t('structureSync.applyButton')}
              </button>
            </div>
          </>
        )}

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button
            className="btn"
            style={{ flex: 1 }}
            onClick={() => {
              if (targetConnId) api.disconnect(targetConnId).catch(() => {})
              onClose()
            }}
          >
            {t('common.close')}
          </button>
        </div>
      </div>
    </div>
  )
}
