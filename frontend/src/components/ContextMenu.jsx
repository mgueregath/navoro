import { useEffect, useRef } from 'react'

// items: [{ label, icon, onClick, danger?, disabled? } | { separator: true }]
// Positioned at (x, y) in viewport coordinates (from a contextmenu event),
// closes on outside click, Escape, or after an item is picked.
export default function ContextMenu({ x, y, items, onClose }) {
  const ref = useRef(null)

  useEffect(() => {
    const onDocDown = (e) => {
      if (!ref.current?.contains(e.target)) onClose()
    }
    const onKey = (e) => {
      if (e.key === 'Escape') onClose()
    }
    document.addEventListener('mousedown', onDocDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDocDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [onClose])

  // Clamp so the menu doesn't render off-screen near the right/bottom edge.
  const style = {
    left: Math.min(x, window.innerWidth - 220),
    top: Math.min(y, window.innerHeight - items.length * 30 - 16),
  }

  return (
    <div ref={ref} className="ctx-menu" style={style}>
      {items.map((it, i) =>
        it.separator ? (
          <div key={i} className="ctx-menu-sep" />
        ) : (
          <button
            key={i}
            className={`ctx-menu-item${it.danger ? ' danger' : ''}`}
            disabled={it.disabled}
            onClick={() => {
              onClose()
              it.onClick()
            }}
          >
            {it.icon}
            <span>{it.label}</span>
          </button>
        ),
      )}
    </div>
  )
}
