import { useRef, useState } from 'react'

const MIN_WIDTH = 60
const DEFAULT_WIDTH = 140

// Per-column pixel widths for a results grid, resizable by dragging a
// handle on the right edge of each header cell. Keyed by column name so
// widths survive re-sorts/re-renders of the same result set.
export function useColumnWidths() {
  const [widths, setWidths] = useState({})
  const dragRef = useRef(null)

  const getWidth = (col) => widths[col] ?? DEFAULT_WIDTH

  const startResize = (col) => (e) => {
    e.preventDefault()
    e.stopPropagation()
    dragRef.current = { col, startX: e.clientX, startWidth: getWidth(col) }

    const onMove = (ev) => {
      const d = dragRef.current
      if (!d) return
      const next = Math.max(MIN_WIDTH, d.startWidth + (ev.clientX - d.startX))
      setWidths((w) => ({ ...w, [d.col]: next }))
    }
    const onUp = () => {
      dragRef.current = null
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
  }

  return { getWidth, startResize }
}
