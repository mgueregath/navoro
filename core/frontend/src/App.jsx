import { useEffect, useState } from 'react'
import { api, config, STANDALONE, normalizeType, KV_ENGINES } from './api'
import Sidebar from './components/Sidebar'
import Workspace from './components/Workspace'
import KeyBrowser from './components/KeyBrowser'
import DetailsPanel from './components/DetailsPanel'
import VaultGate from './components/VaultGate'
import EmbeddedConnectForm from './components/EmbeddedConnectForm'
import ThemeToggle from './components/ThemeToggle'
import './App.css'

function MainArea({ workspace, pendingOpenTable, onDisconnect }) {
  if (KV_ENGINES.has(workspace.dbType)) {
    return <KeyBrowser workspace={workspace} onDisconnect={onDisconnect} />
  }
  return <Workspace workspace={workspace} pendingOpenTable={pendingOpenTable} onDisconnect={onDisconnect} />
}

export default function App() {
  const [vaultStatus, setVaultStatus] = useState(null) // {setup, locked} | null while loading
  const [workspace, setWorkspace] = useState(null) // {connId, dbType, label}
  const [pendingOpenTable, setPendingOpenTable] = useState(null)
  const [selection, setSelection] = useState(null)

  useEffect(() => {
    if (STANDALONE) {
      api.vaultStatus().then(setVaultStatus).catch(() => setVaultStatus({ setup: false, locked: true }))
      return
    }
    // Embedded (condui) mode: sqlite connections have no db credentials of
    // their own (SFTP already established by the host app), so auto-connect.
    if (normalizeType(config.dbType) === 'sqlite') {
      api
        .connect({ session: config.session, dbType: config.dbType, port: Number(config.port) || 0, user: '', password: '', path: config.path })
        .then(({ connId }) => setWorkspace({ connId, dbType: 'sqlite', label: config.path }))
        .catch((e) => alert(String(e.message || e)))
    }
  }, [])

  if (!STANDALONE) {
    if (normalizeType(config.dbType) === 'sqlite') {
      if (!workspace) return <div className="app-loading">Conectando…</div>
    } else if (!workspace) {
      return <EmbeddedConnectForm onConnected={(connId) => setWorkspace({ connId, dbType: normalizeType(config.dbType), label: config.dbType })} />
    }
    return (
      <div id="app-root">
        <div className="main-area">
          <MainArea workspace={workspace} pendingOpenTable={pendingOpenTable} onDisconnect={null} />
        </div>
      </div>
    )
  }

  // Standalone mode below.
  if (!vaultStatus) return <div className="app-loading">Cargando…</div>
  if (!vaultStatus.setup) return <VaultGate mode="setup" onDone={() => setVaultStatus({ setup: true, locked: false })} />
  if (vaultStatus.locked) return <VaultGate mode="unlock" onDone={() => setVaultStatus({ setup: true, locked: false })} />

  return (
    <div id="app-root">
      <Sidebar
        onWorkspaceOpen={(ws) => {
          setWorkspace(ws)
          setSelection(null)
        }}
        onTableSelect={(sel) => setSelection({ ...sel, dbType: workspace?.dbType })}
        onTableOpen={(t) => setPendingOpenTable({ ...t })}
      />
      <div className="main-area">
        <div className="topbar-global">
          <div style={{ flex: 1 }} />
          <ThemeToggle />
        </div>
        {workspace ? (
          <MainArea workspace={workspace} pendingOpenTable={pendingOpenTable} onDisconnect={() => setWorkspace(null)} />
        ) : (
          <div className="empty-hint" style={{ margin: 'auto' }}>
            Selecciona o crea una conexión para empezar.
          </div>
        )}
      </div>
      {selection && <DetailsPanel selection={selection} onClose={() => setSelection(null)} />}
    </div>
  )
}
