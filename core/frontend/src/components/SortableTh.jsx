import { FiChevronUp, FiChevronDown } from 'react-icons/fi'

// A <th> that re-runs the query with an ORDER BY on its column when
// clicked (see Workspace.jsx's sortByColumn — this never reorders rows
// client-side, since the underlying query is often LIMIT-capped) and can
// be resized by dragging its right edge. sort is {col, dir: 'ASC'|'DESC'}
// | null, shared with the tab that owns the query.
export default function SortableTh({ col, width, sort, onSort, onResizeStart }) {
  return (
    <th style={{ width }} onClick={() => onSort(col)}>
      <span className="grid-th-label">
        {col}
        {sort?.col === col && (sort.dir === 'ASC' ? <FiChevronUp size={10} /> : <FiChevronDown size={10} />)}
      </span>
      <span className="grid-resizer" onPointerDown={onResizeStart} onClick={(e) => e.stopPropagation()} />
    </th>
  )
}
