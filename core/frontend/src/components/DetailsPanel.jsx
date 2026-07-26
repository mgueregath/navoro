import { useEffect, useState } from 'react'
import { api } from '../api'
import { useTranslation } from '../i18n'

export default function DetailsPanel({ selection, onClose }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState('table')
  const [columns, setColumns] = useState([])
  const [indexes, setIndexes] = useState([])
  const [foreignKeys, setForeignKeys] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!selection) return
    const { connId, db, schema, table } = selection
    setLoading(true)
    Promise.all([
      api.columns(connId, db, schema, table).catch(() => []),
      api.indexes(connId, db, schema, table).catch(() => []),
      api.foreignKeys(connId, db, schema, table).catch(() => []),
    ]).then(([cols, idx, fks]) => {
      setColumns(cols || [])
      setIndexes(idx || [])
      setForeignKeys(fks || [])
      setLoading(false)
    })
  }, [selection?.connId, selection?.db, selection?.schema, selection?.table])

  if (!selection) return null

  return (
    <div id="details-panel">
      <div className="details-header">
        <span className="font-brand" style={{ fontWeight: 600 }}>
          {t('detailsPanel.title')}
        </span>
        <button className="btn" style={{ padding: '2px 8px' }} onClick={onClose}>
          ✕
        </button>
      </div>
      <div className="details-tabs">
        <button className={`res-tab${tab === 'table' ? ' on' : ''}`} onClick={() => setTab('table')}>
          {t('detailsPanel.tabTable')}
        </button>
        <button className={`res-tab${tab === 'info' ? ' on' : ''}`} onClick={() => setTab('info')}>
          {t('detailsPanel.tabInfo')}
        </button>
      </div>

      <div className="details-body">
        <div className="details-title">
          <span className="details-icon">▤</span>
          <div>
            <div style={{ fontWeight: 600 }}>{selection.table}</div>
            <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{t('detailsPanel.tableLabel')}</div>
          </div>
        </div>

        {loading && <div className="empty-hint">{t('common.loading')}</div>}

        {!loading && tab === 'table' && (
          <>
            <div className="details-section-title">{t('detailsPanel.columns')}</div>
            {columns.map((c) => (
              <div className="details-row" key={c.name}>
                <span>{c.name}</span>
                <span className="details-row-meta">
                  {c.dataType}
                  {c.key === 'PK' && <span className="badge">PK</span>}
                </span>
              </div>
            ))}

            <div className="details-section-title">{t('detailsPanel.indexes')}</div>
            {indexes.length === 0 && <div className="empty-hint small">{t('detailsPanel.noIndexes')}</div>}
            {indexes.map((ix) => (
              <div className="details-row" key={ix.name}>
                <span>{ix.name}</span>
                <span className="details-row-meta">
                  {ix.columns.join(', ')}
                  {ix.unique && <span className="badge">UNIQUE</span>}
                </span>
              </div>
            ))}

            <div className="details-section-title">{t('detailsPanel.foreignKeys')}</div>
            {foreignKeys.length === 0 && <div className="empty-hint small">{t('detailsPanel.noForeignKeys')}</div>}
            {foreignKeys.map((fk) => (
              <div className="details-row" key={fk.name + fk.column}>
                <span>{fk.column}</span>
                <span className="details-row-meta">
                  → {fk.refTable}.{fk.refColumn}
                </span>
              </div>
            ))}

            {foreignKeys.length > 0 && (
              <>
                <div className="details-section-title">{t('common.erDiagram')}</div>
                <MiniErDiagram table={selection.table} columns={columns} foreignKeys={foreignKeys} />
              </>
            )}
          </>
        )}

        {!loading && tab === 'info' && (
          <div className="empty-hint">
            {t('detailsPanel.engine', { engine: selection.dbType || '—' })}
            <br />
            {t('detailsPanel.database', { database: selection.db })}
            {selection.schema && (
              <>
                <br />
                {t('detailsPanel.schema', { schema: selection.schema })}
              </>
            )}
          </div>
        )}
      </div>
    </div>
  )
}

function MiniErDiagram({ table, columns, foreignKeys }) {
  const refTables = [...new Set(foreignKeys.map((fk) => fk.refTable))]
  const pk = columns.find((c) => c.key === 'PK')?.name

  return (
    <svg width="100%" height={70 + refTables.length * 46} className="er-diagram">
      <g transform="translate(8,8)">
        <rect width="120" height="40" rx="6" fill="var(--surface-2)" stroke="var(--accent)" />
        <text x="10" y="16" fontSize="11" fontWeight="600" fill="var(--text)">
          {table}
        </text>
        <text x="10" y="30" fontSize="9" fill="var(--text-muted)">
          {pk ? `${pk} (PK)` : ''}
        </text>
      </g>
      {refTables.map((rt, i) => (
        <g key={rt} transform={`translate(150, ${8 + i * 46})`}>
          <line x1="-30" y1="20" x2="0" y2="20" stroke="var(--accent)" strokeWidth="1.5" />
          <rect width="120" height="40" rx="6" fill="var(--surface-2)" stroke="var(--border)" />
          <text x="10" y="16" fontSize="11" fontWeight="600" fill="var(--text)">
            {rt}
          </text>
          <text x="10" y="30" fontSize="9" fill="var(--text-muted)">
            id (PK)
          </text>
        </g>
      ))}
    </svg>
  )
}
