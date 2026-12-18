import { useEffect, useRef, useState } from 'react'
import { FiArrowRight, FiX } from 'react-icons/fi'
import { TbTable } from 'react-icons/tb'
import { api } from '../api'
import { useTranslation } from '../i18n'

const DEFAULT_WIDTH = 280
const MIN_WIDTH = 200
const MAX_WIDTH = 560

export default function DetailsPanel({ selection, onClose }) {
  const { t } = useTranslation()
  const [width, setWidth] = useState(DEFAULT_WIDTH)
  const [dragging, setDragging] = useState(false)
  const dragOrigin = useRef(null)
  const resize = (next) => setWidth(Math.max(MIN_WIDTH, Math.min(MAX_WIDTH, Math.round(next))))
  const [tab, setTab] = useState('table')
  const [columns, setColumns] = useState([])
  const [indexes, setIndexes] = useState([])
  const [foreignKeys, setForeignKeys] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!selection) return
    const { connId, db, schema, table } = selection
    let cancelled = false
    setLoading(true)
    Promise.all([
      api.columns(connId, db, schema, table).catch(() => []),
      api.indexes(connId, db, schema, table).catch(() => []),
      api.foreignKeys(connId, db, schema, table).catch(() => []),
    ]).then(([cols, idx, fks]) => {
      if (cancelled) return
      setColumns(cols || [])
      setIndexes(idx || [])
      setForeignKeys(fks || [])
      setLoading(false)
    })
    return () => {
      cancelled = true
    }
  }, [selection?.connId, selection?.db, selection?.schema, selection?.table])

  if (!selection) return null

  return (
    <div id="details-panel" style={{ width }}>
      <div
        className="details-resizer"
        data-dragging={dragging}
        role="separator"
        aria-label={t('detailsPanel.resize')}
        aria-orientation="vertical"
        aria-valuemin={MIN_WIDTH}
        aria-valuemax={MAX_WIDTH}
        aria-valuenow={width}
        aria-valuetext={`${width} px`}
        tabIndex={0}
        onPointerDown={(event) => {
          if (event.button !== 0 || !event.isPrimary) return
          event.preventDefault()
          event.currentTarget.setPointerCapture(event.pointerId)
          dragOrigin.current = { x: event.clientX, width }
          setDragging(true)
        }}
        onPointerMove={(event) => {
          if (!event.currentTarget.hasPointerCapture(event.pointerId)) return
          const start = dragOrigin.current
          if (start) resize(start.width + start.x - event.clientX)
        }}
        onLostPointerCapture={() => {
          dragOrigin.current = null
          setDragging(false)
        }}
        onDoubleClick={() => resize(DEFAULT_WIDTH)}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
          event.preventDefault()
          resize(width + (event.key === 'ArrowLeft' ? 16 : -16))
        }}
      />
      <div className="details-header">
        <span className="font-brand" style={{ fontWeight: 600 }}>
          {t('detailsPanel.title')}
        </span>
        <button className="btn" style={{ padding: '2px 8px' }} onClick={onClose} title={t('common.close')}>
          <FiX aria-hidden="true" />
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
          <span className="details-icon"><TbTable size={16} aria-hidden="true" /></span>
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
                  <FiArrowRight aria-hidden="true" /> {fk.refTable}.{fk.refColumn}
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
