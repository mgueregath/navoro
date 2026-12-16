import { useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { useTranslation } from '../i18n'

const MAX_TABLES = 60
const ROW_H = 16
const HEADER_H = 24
const BOX_W = 170
const MAX_VISIBLE_COLS = 8

// Full-schema ER diagram: every table as a box (name + column list, PK/FK
// marked) connected by its foreign keys, laid out with the same style of
// force simulation used for the Neo4j graph view (GraphView.jsx) — plain
// SVG + a small physics loop, no charting/diagramming library.
//
// schema is scoped contextually per engine: for engines with a real schema
// level (Postgres, SQL Server), the diagram is per-schema — a whole
// database usually spans several schemas with unrelated tables, so
// diagramming "the database" would mix them together. For engines whose
// tree collapses schema to a single implicit one (MySQL, SQLite), schema
// is '' and the diagram is effectively per-database, which is the same
// thing there. See Sidebar.jsx's openDatabaseMenu/openSchemaMenu.
export default function SchemaDiagram({ connId, database, schema = '', onClose }) {
  const { t } = useTranslation()
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const simRef = useRef({ nodes: [], edges: [], byId: new Map() })
  const [, forceTick] = useState(0)
  const svgRef = useRef(null)
  const dragRef = useRef(null)
  const [view, setView] = useState({ x: 0, y: 0, scale: 1 })

  const width = 1000
  const height = 640

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    api
      .tables(connId, database, schema)
      .then(async (tables) => {
        if (cancelled) return
        const capped = (tables || []).slice(0, MAX_TABLES)
        const details = await Promise.all(
          capped.map(async (t) => {
            const [cols, fks] = await Promise.all([
              api.columns(connId, database, schema, t).catch(() => []),
              api.foreignKeys(connId, database, schema, t).catch(() => []),
            ])
            return { table: t, cols: cols || [], fks: fks || [] }
          }),
        )
        if (cancelled) return
        const angleStep = (2 * Math.PI) / Math.max(details.length, 1)
        const nodes = details.map((d, i) => {
          const h = HEADER_H + Math.min(d.cols.length, MAX_VISIBLE_COLS) * ROW_H + (d.cols.length > MAX_VISIBLE_COLS ? ROW_H : 0)
          return {
            id: d.table,
            cols: d.cols,
            w: BOX_W,
            h,
            x: width / 2 + Math.cos(i * angleStep) * 260,
            y: height / 2 + Math.sin(i * angleStep) * 260,
            vx: 0,
            vy: 0,
            fx: null,
            fy: null,
          }
        })
        const byId = new Map(nodes.map((n) => [n.id, n]))
        const edges = []
        for (const d of details) {
          for (const fk of d.fks) {
            if (byId.has(fk.refTable) && byId.has(d.table) && fk.refTable !== d.table) {
              edges.push({ id: `${d.table}.${fk.column}->${fk.refTable}`, from: d.table, to: fk.refTable, label: fk.column })
            }
          }
        }
        simRef.current = { nodes, edges, byId }
        setLoading(false)
        runSimulation()
      })
      .catch((e) => {
        if (!cancelled) {
          setError(String(e.message || e))
          setLoading(false)
        }
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connId, database, schema])

  const runSimulation = () => {
    let ticks = 0
    const maxTicks = 260
    const step = () => {
      const { nodes, edges, byId } = simRef.current
      const alpha = Math.max(0, 1 - ticks / maxTicks)
      if (alpha > 0 && nodes.length > 0) {
        for (let i = 0; i < nodes.length; i++) {
          for (let j = i + 1; j < nodes.length; j++) {
            const a = nodes[i]
            const b = nodes[j]
            let dx = a.x - b.x
            let dy = a.y - b.y
            const dist2 = dx * dx + dy * dy || 0.01
            const force = (9000 * alpha) / dist2
            const dist = Math.sqrt(dist2)
            dx /= dist
            dy /= dist
            a.vx += dx * force
            a.vy += dy * force
            b.vx -= dx * force
            b.vy -= dy * force
          }
        }
        for (const e of edges) {
          const a = byId.get(e.from)
          const b = byId.get(e.to)
          const dx = b.x - a.x
          const dy = b.y - a.y
          const dist = Math.sqrt(dx * dx + dy * dy) || 0.01
          const f = (dist - 260) * 0.015 * alpha
          const ux = dx / dist
          const uy = dy / dist
          a.vx += ux * f
          a.vy += uy * f
          b.vx -= ux * f
          b.vy -= uy * f
        }
        for (const n of nodes) {
          n.vx += (width / 2 - n.x) * 0.001 * alpha
          n.vy += (height / 2 - n.y) * 0.001 * alpha
        }
        for (const n of nodes) {
          if (n.fx != null) {
            n.x = n.fx
            n.y = n.fy
            n.vx = 0
            n.vy = 0
            continue
          }
          n.vx *= 0.85
          n.vy *= 0.85
          n.x += n.vx
          n.y += n.vy
        }
        ticks++
        forceTick((t) => t + 1)
        requestAnimationFrame(step)
      }
    }
    requestAnimationFrame(step)
  }

  const toSvgPoint = (clientX, clientY) => {
    const rect = svgRef.current.getBoundingClientRect()
    return { x: (clientX - rect.left - view.x) / view.scale, y: (clientY - rect.top - view.y) / view.scale }
  }

  const onNodePointerDown = (node) => (e) => {
    e.stopPropagation()
    const p = toSvgPoint(e.clientX, e.clientY)
    dragRef.current = { node, offX: node.x - p.x, offY: node.y - p.y }
    node.fx = node.x
    node.fy = node.y
  }
  const onBackgroundPointerDown = (e) => {
    dragRef.current = { pan: true, startX: e.clientX, startY: e.clientY, origX: view.x, origY: view.y }
  }
  const onPointerMove = (e) => {
    const d = dragRef.current
    if (!d) return
    if (d.pan) {
      setView((v) => ({ ...v, x: d.origX + (e.clientX - d.startX), y: d.origY + (e.clientY - d.startY) }))
    } else {
      const p = toSvgPoint(e.clientX, e.clientY)
      d.node.fx = p.x + d.offX
      d.node.fy = p.y + d.offY
      d.node.x = d.node.fx
      d.node.y = d.node.fy
      forceTick((t) => t + 1)
    }
  }
  const onPointerUp = () => {
    dragRef.current = null
  }
  const onWheel = (e) => {
    e.preventDefault()
    const factor = e.deltaY < 0 ? 1.1 : 0.9
    setView((v) => ({ ...v, scale: Math.min(3, Math.max(0.2, v.scale * factor)) }))
  }

  const { nodes, edges, byId } = simRef.current

  return (
    <div className="overlay">
      <div className="overlay-card er-modal">
        <div style={{ display: 'flex', alignItems: 'center', marginBottom: 8 }}>
          <h2 className="font-brand" style={{ marginBottom: 0 }}>
            {schema ? t('schemaDiagram.titleWithSchema', { database, schema }) : t('schemaDiagram.title', { database })}
          </h2>
          <div style={{ flex: 1 }} />
          <button className="btn" onClick={onClose}>
            {t('common.close')}
          </button>
        </div>

        {loading && <div className="empty-hint">{t('schemaDiagram.loading')}</div>}
        {error && <div className="error-text">{error}</div>}

        {!loading && !error && (
          <svg
            ref={svgRef}
            width="100%"
            height={height}
            style={{ background: 'var(--surface-2)', borderRadius: 8, cursor: 'grab' }}
            onPointerDown={onBackgroundPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerUp}
            onPointerLeave={onPointerUp}
            onWheel={onWheel}
          >
            <defs>
              <marker id="er-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                <path d="M 0 0 L 10 5 L 0 10 z" fill="var(--accent)" />
              </marker>
            </defs>
            <g transform={`translate(${view.x} ${view.y}) scale(${view.scale})`}>
              {edges.map((e) => {
                const a = byId.get(e.from)
                const b = byId.get(e.to)
                if (!a || !b) return null
                return (
                  <line
                    key={e.id}
                    x1={a.x}
                    y1={a.y}
                    x2={b.x}
                    y2={b.y}
                    stroke="var(--accent)"
                    strokeWidth={1.3}
                    opacity={0.6}
                    markerEnd="url(#er-arrow)"
                  />
                )
              })}
              {nodes.map((n) => (
                <g key={n.id} transform={`translate(${n.x - n.w / 2} ${n.y - n.h / 2})`} onPointerDown={onNodePointerDown(n)} style={{ cursor: 'grab' }}>
                  <rect width={n.w} height={n.h} rx={6} fill="var(--surface)" stroke="var(--border)" />
                  <rect width={n.w} height={HEADER_H} rx={6} fill="var(--navy-900)" />
                  <rect y={HEADER_H - 6} width={n.w} height={6} fill="var(--navy-900)" />
                  <text x={8} y={16} fontSize={11} fontWeight={700} fill="#fff">
                    {n.id}
                  </text>
                  {n.cols.slice(0, MAX_VISIBLE_COLS).map((c, i) => (
                    <text key={c.name} x={8} y={HEADER_H + 12 + i * ROW_H} fontSize={10} fill="var(--text)">
                      {c.name}
                      {c.key === 'PK' && <tspan fill="var(--accent)"> PK</tspan>}
                      {c.key === 'FK' && <tspan fill="var(--text-muted)"> FK</tspan>}
                    </text>
                  ))}
                  {n.cols.length > MAX_VISIBLE_COLS && (
                    <text x={8} y={HEADER_H + 12 + MAX_VISIBLE_COLS * ROW_H} fontSize={9} fill="var(--text-muted)">
                      {t('schemaDiagram.moreColumns', { n: n.cols.length - MAX_VISIBLE_COLS })}
                    </text>
                  )}
                </g>
              ))}
            </g>
          </svg>
        )}
        <div className="graph-legend">{t('schemaDiagram.legend', { tables: nodes.length, edges: edges.length })}</div>
      </div>
    </div>
  )
}
