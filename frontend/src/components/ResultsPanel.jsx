import { useEffect, useState } from 'react'
import { FiDownload, FiLoader } from 'react-icons/fi'
import GraphView from './GraphView'
import EditableGrid from './EditableGrid'
import SortableTh from './SortableTh'
import { toCSV, downloadBlob } from '../sql'
import { useTranslation } from '../i18n'
import { useColumnWidths } from '../hooks/useColumnWidths'

export default function ResultsPanel({ result, error, elapsedMs, editable, running, sortState, onSort }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState('results')
  const hasGraph = !!result?.graph?.nodes?.length
  const resultColumns = result?.columns || []
  const { getWidth, startResize } = useColumnWidths()

  const exportCSV = () => {
    downloadBlob('resultado.csv', toCSV(result.columns || [], result.rows || []), 'text/csv;charset=utf-8')
  }
  const exportJSON = () => {
    const cols = result.columns || []
    const objects = (result.rows || []).map((row) => Object.fromEntries(cols.map((c, i) => [c, row[i]])))
    downloadBlob('resultado.json', JSON.stringify(objects, null, 2), 'application/json')
  }

  // Auto-switch to the graph view when a graph-shaped result (Neo4j) comes
  // in, since that's almost always more useful than the flattened table.
  useEffect(() => {
    if (running) setTab('results')
    else if (error) setTab('messages')
    else if (hasGraph) setTab('chart')
    else if (tab === 'chart') setTab('results')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [result, running, error])

  return (
    <div className="results-panel">
      <div className="results-tabs">
        <button className={`res-tab${tab === 'results' ? ' on' : ''}`} onClick={() => setTab('results')}>
          {t('resultsPanel.tabResults')}
        </button>
        <button className={`res-tab${tab === 'chart' ? ' on' : ''}`} onClick={() => setTab('chart')}>
          {hasGraph ? t('resultsPanel.tabGraph') : t('resultsPanel.tabChart')}
        </button>
        <button className={`res-tab${tab === 'messages' ? ' on' : ''}`} onClick={() => setTab('messages')}>
          {t('resultsPanel.tabMessages')}
        </button>
        <div style={{ flex: 1 }} />
        {result && (
          <>
            <button className="btn btn-icon results-export-btn" onClick={exportCSV}>
              <FiDownload size={11} /> CSV
            </button>
            <button className="btn btn-icon results-export-btn" onClick={exportJSON}>
              <FiDownload size={11} /> JSON
            </button>
            <span className="results-meta">
              {t('resultsPanel.rowsCount', { count: result.rowCount ?? result.rows?.length ?? 0 })}
              {elapsedMs != null ? ` · ${t('resultsPanel.msSuffix', { ms: elapsedMs })}` : ''}
            </span>
          </>
        )}
      </div>

      {running && (
        <div className="results-loading" role="status">
          <FiLoader className="spin" size={22} aria-hidden="true" />
          {t('common.loading')}
        </div>
      )}

      {!running && tab === 'results' && (
        <div className="results-body">
          {!result && !error && <div className="empty-hint">{t('resultsPanel.emptyHint')}</div>}
          {result && editable ? (
            <EditableGrid result={result} editable={editable} sortState={sortState} onSort={onSort} running={running} />
          ) : (
            result && (
              <table className="grid grid--resizable">
                <thead>
                  <tr>
                    {resultColumns.map((c) => (
                      <SortableTh key={c} col={c} width={getWidth(c)} sort={sortState} onSort={onSort} onResizeStart={startResize(c)} />
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {(result.rows || []).map((row, i) => (
                    <tr key={i}>
                      {row.map((v, j) => (
                        <td key={j}>{v === '' || v === null ? <span className="null-val">{t('common.null')}</span> : String(v)}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            )
          )}
        </div>
      )}

      {!running && tab === 'chart' && (
        <div className="results-body">
          {hasGraph ? <GraphView graph={result.graph} /> : <div className="empty-hint">{t('resultsPanel.chartUnavailable')}</div>}
        </div>
      )}

      {!running && tab === 'messages' && (
        <div className="results-body messages-body">
          {error ? <div className="error-text">{error}</div> : <div className="empty-hint">{t('resultsPanel.noMessages')}</div>}
        </div>
      )}
    </div>
  )
}
