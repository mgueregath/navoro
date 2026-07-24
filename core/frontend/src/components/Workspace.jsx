import { useEffect, useRef, useState } from 'react'
import { api } from '../api'
import TopBar from './TopBar'
import QueryEditor from './QueryEditor'
import ResultsPanel from './ResultsPanel'

let nextTabId = 1

function newTab(sql = '') {
  return { id: nextTabId++, label: `Query ${nextTabId - 1}`, sql, result: null, error: '', elapsedMs: null }
}

export default function Workspace({ workspace, pendingOpenTable, onDisconnect }) {
  const { connId, dbType, label } = workspace
  const [databases, setDatabases] = useState([])
  const [currentDb, setCurrentDb] = useState('')
  const [tabs, setTabs] = useState([newTab()])
  const [activeTabId, setActiveTabId] = useState(tabs[0].id)
  const [running, setRunning] = useState(false)
  const lastOpenedTable = useRef(null)

  useEffect(() => {
    api.databases(connId).then((dbs) => setDatabases(dbs || []))
  }, [connId])

  useEffect(() => {
    if (!pendingOpenTable || pendingOpenTable === lastOpenedTable.current) return
    lastOpenedTable.current = pendingOpenTable
    const { db, schema, table } = pendingOpenTable
    setCurrentDb(db)
    const qualified = schema ? `${schema}.${table}` : table
    const tab = newTab(`SELECT * FROM ${qualified} LIMIT 100;`)
    tab.label = table
    setTabs((t) => [...t, tab])
    setActiveTabId(tab.id)
  }, [pendingOpenTable])

  const activeTab = tabs.find((t) => t.id === activeTabId) || tabs[0]

  const updateTab = (id, patch) => setTabs((ts) => ts.map((t) => (t.id === id ? { ...t, ...patch } : t)))

  const addTab = () => {
    const tab = newTab()
    setTabs((t) => [...t, tab])
    setActiveTabId(tab.id)
  }

  const closeTab = (id) => {
    setTabs((ts) => {
      const remaining = ts.filter((t) => t.id !== id)
      if (remaining.length === 0) {
        const fresh = newTab()
        setActiveTabId(fresh.id)
        return [fresh]
      }
      if (activeTabId === id) setActiveTabId(remaining[remaining.length - 1].id)
      return remaining
    })
  }

  const run = async () => {
    if (!activeTab.sql.trim()) return
    setRunning(true)
    const started = performance.now()
    try {
      const result = await api.query(connId, currentDb, activeTab.sql)
      const elapsedMs = Math.round(performance.now() - started)
      if (result.error) {
        updateTab(activeTab.id, { result: null, error: result.error, elapsedMs })
      } else {
        updateTab(activeTab.id, { result, error: '', elapsedMs })
      }
    } catch (e) {
      updateTab(activeTab.id, { result: null, error: String(e.message || e), elapsedMs: null })
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="workspace">
      <TopBar
        label={label}
        dbType={dbType}
        databases={databases}
        currentDb={currentDb}
        onDbChange={setCurrentDb}
        onRun={run}
        running={running}
        onDisconnect={
          onDisconnect &&
          (() => {
            api.disconnect(connId).catch(() => {})
            onDisconnect()
          })
        }
      />
      <div className="query-tabs">
        {tabs.map((t) => (
          <div key={t.id} className={`query-tab${t.id === activeTabId ? ' on' : ''}`} onClick={() => setActiveTabId(t.id)}>
            {t.label}
            <span
              className="query-tab-close"
              onClick={(e) => {
                e.stopPropagation()
                closeTab(t.id)
              }}
            >
              ×
            </span>
          </div>
        ))}
        <button className="query-tab-add" onClick={addTab}>
          +
        </button>
      </div>
      <QueryEditor value={activeTab.sql} onChange={(v) => updateTab(activeTab.id, { sql: v })} onRun={run} running={running} />
      <ResultsPanel result={activeTab.result} error={activeTab.error} elapsedMs={activeTab.elapsedMs} />
    </div>
  )
}
