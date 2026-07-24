import { useEffect, useState } from 'react'
import GraphView from './GraphView'

export default function ResultsPanel({ result, error, elapsedMs }) {
  const [tab, setTab] = useState('results')
  const hasGraph = !!result?.graph?.nodes?.length

  // Auto-switch to the graph view when a graph-shaped result (Neo4j) comes
  // in, since that's almost always more useful than the flattened table.
  useEffect(() => {
    if (hasGraph) setTab('chart')
    else if (tab === 'chart') setTab('results')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [result])

  return (
    <div className="results-panel">
      <div className="results-tabs">
        <button className={`res-tab${tab === 'results' ? ' on' : ''}`} onClick={() => setTab('results')}>
          Resultados
        </button>
        <button className={`res-tab${tab === 'chart' ? ' on' : ''}`} onClick={() => setTab('chart')}>
          {hasGraph ? 'Grafo' : 'Gráfica'}
        </button>
        <button className={`res-tab${tab === 'messages' ? ' on' : ''}`} onClick={() => setTab('messages')}>
          Mensajes
        </button>
        <div style={{ flex: 1 }} />
        {result && (
          <span className="results-meta">
            {result.rowCount ?? result.rows?.length ?? 0} filas{elapsedMs != null ? ` · ${elapsedMs} ms` : ''}
          </span>
        )}
      </div>

      {tab === 'results' && (
        <div className="results-body">
          {!result && !error && <div className="empty-hint">Ejecuta una consulta para ver resultados</div>}
          {result && (
            <table className="grid">
              <thead>
                <tr>
                  {(result.columns || []).map((c) => (
                    <th key={c}>{c}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {(result.rows || []).map((row, i) => (
                  <tr key={i}>
                    {row.map((v, j) => (
                      <td key={j}>{v === '' || v === null ? <span className="null-val">NULL</span> : String(v)}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      {tab === 'chart' && (
        <div className="results-body">
          {hasGraph ? (
            <GraphView graph={result.graph} />
          ) : (
            <div className="empty-hint">Graficar resultados aún no está disponible.</div>
          )}
        </div>
      )}

      {tab === 'messages' && (
        <div className="results-body messages-body">
          {error ? <div className="error-text">{error}</div> : <div className="empty-hint">Sin mensajes.</div>}
        </div>
      )}
    </div>
  )
}
