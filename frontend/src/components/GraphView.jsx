import { useEffect, useMemo, useRef, useState } from 'react'
import { FiCircle, FiX } from 'react-icons/fi'
import { useTranslation } from '../i18n'

// Simple force-directed layout (repulsion + spring edges + centering),
// run entirely client-side so we don't need to add a graphing library just
// for Neo4j's query results. Runs a fixed number of cooling ticks on mount/
// when the graph changes, then settles; nodes stay draggable afterwards.
const PALETTE = ['#1ba89c', '#e07a3f', '#a91d22', '#4591ed', '#b56ce0', '#47a248', '#c09a1e', '#008cc1', '#d82c20', '#ce2b64']

function colorFor(label) {
  if (!label) return 'var(--gray-500)'
  let h = 0
  for (let i = 0; i < label.length; i++) h = (h * 31 + label.charCodeAt(i)) >>> 0
  return PALETTE[h % PALETTE.length]
}

export default function GraphView({ graph }) {
  const { t } = useTranslation()
  const svgRef = useRef(null)
  const simRef = useRef({ nodes: [], edges: [] })
  const [, forceTick] = useState(0)
  const [selected, setSelected] = useState(null)
  const [view, setView] = useState({ x: 0, y: 0, scale: 1 })
  const dragRef = useRef(null) // {type:'node'|'pan', id, startX, startY, origX, origY}

  const width = 900
  const height = 560

  useEffect(() => {
    const nodeIds = graph.nodes.map((n) => n.id)
    const angleStep = (2 * Math.PI) / Math.max(nodeIds.length, 1)
    const nodes = graph.nodes.map((n, i) => ({
      ...n,
      x: width / 2 + Math.cos(i * angleStep) * 120,
      y: height / 2 + Math.sin(i * angleStep) * 120,
      vx: 0,
      vy: 0,
      fx: null,
      fy: null,
    }))
    const byId = new Map(nodes.map((n) => [n.id, n]))
    const edges = graph.edges.filter((e) => byId.has(e.from) && byId.has(e.to)).map((e) => ({ ...e }))
    simRef.current = { nodes, edges, byId }
    setSelected(null)
    setView({ x: 0, y: 0, scale: 1 })

    let ticks = 0
    const maxTicks = 300
    let raf
    const step = () => {
      const { nodes, edges, byId } = simRef.current
      const alpha = Math.max(0, 1 - ticks / maxTicks)
      if (alpha > 0 && nodes.length > 0) {
        // repulsion
        for (let i = 0; i < nodes.length; i++) {
          for (let j = i + 1; j < nodes.length; j++) {
            const a = nodes[i]
            const b = nodes[j]
            let dx = a.x - b.x
            let dy = a.y - b.y
            let dist2 = dx * dx + dy * dy || 0.01
            const force = (2200 * alpha) / dist2
            const dist = Math.sqrt(dist2)
            dx /= dist
            dy /= dist
            a.vx += dx * force
            a.vy += dy * force
            b.vx -= dx * force
            b.vy -= dy * force
          }
        }
        // springs
        for (const e of edges) {
          const a = byId.get(e.from)
          const b = byId.get(e.to)
          const dx = b.x - a.x
          const dy = b.y - a.y
          const dist = Math.sqrt(dx * dx + dy * dy) || 0.01
          const targetLen = 140
          const f = (dist - targetLen) * 0.02 * alpha
          const ux = dx / dist
          const uy = dy / dist
          a.vx += ux * f
          a.vy += uy * f
          b.vx -= ux * f
          b.vy -= uy * f
        }
        // centering
        for (const n of nodes) {
          n.vx += (width / 2 - n.x) * 0.002 * alpha
          n.vy += (height / 2 - n.y) * 0.002 * alpha
        }
        // integrate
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
        raf = requestAnimationFrame(step)
      }
    }
    raf = requestAnimationFrame(step)
    return () => cancelAnimationFrame(raf)
  }, [graph])

  const degree = useMemo(() => {
    const d = new Map()
    for (const e of graph.edges) {
      d.set(e.from, (d.get(e.from) || 0) + 1)
      d.set(e.to, (d.get(e.to) || 0) + 1)
    }
    return d
  }, [graph])

  const toSvgPoint = (clientX, clientY) => {
    const rect = svgRef.current.getBoundingClientRect()
    return {
      x: (clientX - rect.left - view.x) / view.scale,
      y: (clientY - rect.top - view.y) / view.scale,
    }
  }

  const onNodePointerDown = (node) => (e) => {
    e.stopPropagation()
    const p = toSvgPoint(e.clientX, e.clientY)
    dragRef.current = { type: 'node', node, offX: node.x - p.x, offY: node.y - p.y }
    node.fx = node.x
    node.fy = node.y
    setSelected(node)
  }

  const onBackgroundPointerDown = (e) => {
    dragRef.current = { type: 'pan', startX: e.clientX, startY: e.clientY, origX: view.x, origY: view.y }
  }

  const onPointerMove = (e) => {
    const drag = dragRef.current
    if (!drag) return
    if (drag.type === 'node') {
      const p = toSvgPoint(e.clientX, e.clientY)
      drag.node.fx = p.x + drag.offX
      drag.node.fy = p.y + drag.offY
      drag.node.x = drag.node.fx
      drag.node.y = drag.node.fy
      forceTick((t) => t + 1)
    } else if (drag.type === 'pan') {
      setView((v) => ({ ...v, x: drag.origX + (e.clientX - drag.startX), y: drag.origY + (e.clientY - drag.startY) }))
    }
  }

  const onPointerUp = () => {
    dragRef.current = null
  }

  const onWheel = (e) => {
    e.preventDefault()
    const factor = e.deltaY < 0 ? 1.1 : 0.9
    setView((v) => ({ ...v, scale: Math.min(3, Math.max(0.25, v.scale * factor)) }))
  }

  const { nodes, edges, byId } = simRef.current

  if (!graph || graph.nodes.length === 0) {
    return <div className="empty-hint">{t('graphView.noNodes')}</div>
  }

  return (
    <div className="graph-view">
      <svg
        ref={svgRef}
        width="100%"
        height={height}
        style={{ background: 'var(--surface-2)', borderRadius: 8, cursor: dragRef.current?.type === 'pan' ? 'grabbing' : 'grab' }}
        onPointerDown={onBackgroundPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerLeave={onPointerUp}
        onWheel={onWheel}
      >
        <defs>
          <marker id="graph-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M 0 0 L 10 5 L 0 10 z" fill="var(--text-muted)" />
          </marker>
        </defs>
        <g transform={`translate(${view.x} ${view.y}) scale(${view.scale})`}>
          {edges.map((e) => {
            const a = byId.get(e.from)
            const b = byId.get(e.to)
            if (!a || !b) return null
            const mx = (a.x + b.x) / 2
            const my = (a.y + b.y) / 2
            const dx = b.x - a.x
            const dy = b.y - a.y
            const dist = Math.sqrt(dx * dx + dy * dy) || 1
            const r = 18
            const x1 = a.x + (dx / dist) * r
            const y1 = a.y + (dy / dist) * r
            const x2 = b.x - (dx / dist) * r
            const y2 = b.y - (dy / dist) * r
            return (
              <g key={e.id}>
                <line x1={x1} y1={y1} x2={x2} y2={y2} stroke="var(--border)" strokeWidth={1.5} markerEnd="url(#graph-arrow)" />
                <text x={mx} y={my} textAnchor="middle" fontSize={9} fill="var(--text-muted)" className="font-mono" style={{ paintOrder: 'stroke', stroke: 'var(--surface-2)', strokeWidth: 3 }}>
                  {e.type}
                </text>
              </g>
            )
          })}
          {nodes.map((n) => {
            const label = n.labels?.[0] || t('graphView.unlabeled')
            const color = colorFor(label)
            const radius = 14 + Math.min(10, (degree.get(n.id) || 0) * 1.5)
            return (
              <g key={n.id} transform={`translate(${n.x} ${n.y})`} onPointerDown={onNodePointerDown(n)} style={{ cursor: 'grab' }}>
                <circle
                  r={radius}
                  fill={color}
                  stroke={selected?.id === n.id ? 'var(--accent-strong)' : 'var(--surface)'}
                  strokeWidth={selected?.id === n.id ? 3 : 2}
                />
                <text y={radius + 12} textAnchor="middle" fontSize={10} fill="var(--text)">
                  {label}
                </text>
              </g>
            )
          })}
        </g>
      </svg>

      {selected && (
        <div className="graph-details">
          <div className="graph-details-head">
            <FiCircle size={10} fill="currentColor" color={colorFor(selected.labels?.[0])} aria-hidden="true" />
            {selected.labels?.join(', ') || t('graphView.unlabeled')}
            <button className="graph-details-close" title={t('common.close')} onClick={() => setSelected(null)}>
              <FiX aria-hidden="true" />
            </button>
          </div>
          <table className="grid">
            <tbody>
              {Object.entries(selected.props || {}).map(([k, v]) => (
                <tr key={k}>
                  <td className="font-mono">{k}</td>
                  <td>{typeof v === 'object' ? JSON.stringify(v) : String(v)}</td>
                </tr>
              ))}
              {Object.keys(selected.props || {}).length === 0 && (
                <tr>
                  <td colSpan={2} className="null-val">
                    {t('graphView.noProperties')}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      <div className="graph-legend">{t('graphView.legend', { nodes: nodes.length, edges: edges.length })}</div>
    </div>
  )
}
