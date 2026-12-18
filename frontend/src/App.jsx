import { useEffect, useState } from 'react'
import { FiInfo } from 'react-icons/fi'
import { api, config, STANDALONE, normalizeType, KV_ENGINES, IS_MAC } from './api'
import { useTranslation } from './i18n'
import Sidebar from './components/Sidebar'
import Workspace from './components/Workspace'
import KeyBrowser from './components/KeyBrowser'
import DetailsPanel from './components/DetailsPanel'
import VaultGate from './components/VaultGate'
import EmbeddedConnectForm from './components/EmbeddedConnectForm'
import ThemeToggle from './components/ThemeToggle'
import AboutModal from './components/AboutModal'
import Logo from './components/Logo'
import './App.css'

function MainArea({ workspace, pendingOpenTable, pendingOpenTool, onDisconnect, openConnections, onConnectionClosed, tabsPortalTarget }) {
  if (KV_ENGINES.has(workspace.dbType)) {
    return <KeyBrowser workspace={workspace} onDisconnect={onDisconnect} />
  }
  return (
    <Workspace
      workspace={workspace}
      pendingOpenTable={pendingOpenTable}
      pendingOpenTool={pendingOpenTool}
      onDisconnect={onDisconnect}
      openConnections={openConnections}
      onConnectionClosed={onConnectionClosed}
      tabsPortalTarget={tabsPortalTarget}
    />
  )
}

export default function App() {
  const { t } = useTranslation()
  const [vaultStatus, setVaultStatus] = useState(null) // {setup, locked} | null while loading
  const [workspace, setWorkspace] = useState(null) // {connId, dbType, label}
  const [pendingOpenTable, setPendingOpenTable] = useState(null)
  const [pendingOpenTool, setPendingOpenTool] = useState(null)
  const [selection, setSelection] = useState(null)
  // Connections currently open on the backend (not yet disconnected) — fed
  // to Workspace's "new tab" picker so it only offers connections that are
  // actually usable right now, not every saved connection.
  const [openConnections, setOpenConnections] = useState([]) // [{connId, dbType, name}]
  const closeConnection = (connId) => setOpenConnections((cs) => cs.filter((c) => c.connId !== connId))
  // DOM node inside the title bar that Workspace portals its query-tab bar
  // into (see Workspace.jsx) — a state (not a plain ref) so its first mount
  // triggers a re-render, since the portal target must exist before anyone
  // can portal into it.
  const [tabsSlot, setTabsSlot] = useState(null)
  const [aboutOpen, setAboutOpen] = useState(false)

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

  const openTable = (selection, preview) => {
    setSelection({ ...selection, dbType: workspace?.dbType })
    setPendingOpenTable({ ...selection, preview })
  }

  let body
  if (!STANDALONE) {
    if (normalizeType(config.dbType) === 'sqlite') {
      body = !workspace ? <div className="app-loading">{t('app.connecting')}</div> : null
    } else if (!workspace) {
      body = <EmbeddedConnectForm onConnected={(connId) => setWorkspace({ connId, dbType: normalizeType(config.dbType), label: `${config.dbType}:${config.port}` })} />
    }
    if (!body && workspace) {
      body = (
        <>
          <Sidebar
            key={workspace.connId}
            embedded={workspace}
            onTableSelect={(sel) => openTable(sel, true)}
            onTableOpen={(sel) => openTable(sel, false)}
          />
          <div className="main-area">
            <MainArea workspace={workspace} pendingOpenTable={pendingOpenTable} onDisconnect={null} openConnections={[workspace]} tabsPortalTarget={tabsSlot} />
          </div>
        </>
      )
    }
  } else if (!vaultStatus) {
    body = <div className="app-loading">{t('common.loading')}</div>
  } else if (!vaultStatus.setup) {
    body = <VaultGate mode="setup" onDone={() => setVaultStatus({ setup: true, locked: false })} />
  } else if (vaultStatus.locked) {
    body = <VaultGate mode="unlock" onDone={() => setVaultStatus({ setup: true, locked: false })} />
  } else {
    body = (
      <>
        <Sidebar
          onWorkspaceOpen={(ws) => {
            setWorkspace(ws)
            setSelection(null)
          }}
          onTableSelect={(sel) => openTable(sel, true)}
          onTableOpen={(sel) => openTable(sel, false)}
          onOpenTool={(tool) => setPendingOpenTool({ tool })}
          onConnectionOpened={(conn) => setOpenConnections((cs) => (cs.some((c) => c.connId === conn.connId) ? cs : [...cs, conn]))}
          onConnectionClosed={closeConnection}
        />
        <div className="main-area">
          {workspace ? (
            <MainArea
              workspace={workspace}
              pendingOpenTable={pendingOpenTable}
              pendingOpenTool={pendingOpenTool}
              onDisconnect={() => setWorkspace(null)}
              openConnections={openConnections}
              onConnectionClosed={closeConnection}
              tabsPortalTarget={tabsSlot}
            />
          ) : (
            <div className="empty-hint" style={{ margin: 'auto' }}>
              {t('app.selectConnection')}
            </div>
          )}
        </div>
        {selection && <DetailsPanel selection={selection} onClose={() => setSelection(null)} />}
      </>
    )
  }

  return (
    <div className="app-shell">
      <div className={`app-titlebar${IS_MAC ? ' mac' : ''}`}>
        <div className="app-titlebar-brand">
          <Logo height={30} />
        </div>
        <div className="titlebar-tabs-slot" ref={setTabsSlot} />
        {STANDALONE && (
          <button className="btn" onClick={() => setAboutOpen(true)} title={t('about.openButton')}>
            <FiInfo />
          </button>
        )}
        <ThemeToggle />
      </div>
      <div id="app-root">{body}</div>
      {aboutOpen && <AboutModal onClose={() => setAboutOpen(false)} />}
    </div>
  )
}
