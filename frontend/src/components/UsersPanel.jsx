import { useEffect, useState } from 'react'
import { FiPlus, FiTrash2, FiLoader } from 'react-icons/fi'
import { api } from '../api'
import Select from './Select'
import { useTranslation } from '../i18n'
import CreateUserModal from './CreateUserModal'

// Columns offered in the per-database grid. Engines with a completely
// different privilege vocabulary (Mongo roles, Redis ACL rules, ES role
// names) still work via the "otro privilegio" row below the grid.
const GRID_PRIVILEGES = ['SELECT', 'INSERT', 'UPDATE', 'DELETE', 'ALL']
const BASIC_PRIVILEGES = ['SELECT', 'INSERT', 'UPDATE', 'DELETE']

// Full-panel version of user/permission management, hosted as a Workspace
// tab (see Workspace.jsx's newToolTab) rather than a modal — management
// screens like this benefit from staying open alongside query tabs instead
// of blocking the whole window.
export default function UsersPanel({ connId }) {
  const { t } = useTranslation()
  const [users, setUsers] = useState([])
  const [error, setError] = useState(null)
  const [showCreate, setShowCreate] = useState(false)
  const [selected, setSelected] = useState(null) // user name

  const [databases, setDatabases] = useState([])
  const [grants, setGrants] = useState([]) // GrantInfo[] for the selected user, [] while loading/unsupported
  const [grantsSupported, setGrantsSupported] = useState(true)
  const [loadingGrants, setLoadingGrants] = useState(false)
  const [togglingKey, setTogglingKey] = useState(null) // "db|privilege" currently in flight

  const [customDb, setCustomDb] = useState('')
  const [customPrivilege, setCustomPrivilege] = useState('')
  const [customBusy, setCustomBusy] = useState(false)
  const [actionMsg, setActionMsg] = useState(null)

  const load = () =>
    api
      .listUsers(connId)
      .then(setUsers)
      .catch((e) => setError(String(e.message || e)))

  useEffect(() => {
    load()
    api
      .databases(connId)
      .then((dbs) => setDatabases(dbs || []))
      .catch(() => setDatabases([]))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connId])

  const selectedUser = users.find((u) => u.name === selected)

  const loadGrants = (name) => {
    setLoadingGrants(true)
    api
      .listGrants(connId, name)
      .then((g) => {
        setGrants(g || [])
        setGrantsSupported(true)
      })
      .catch(() => {
        setGrants([])
        setGrantsSupported(false)
      })
      .finally(() => setLoadingGrants(false))
  }

  useEffect(() => {
    if (!selectedUser || selectedUser.superuser) return
    loadGrants(selectedUser.name)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected])

  const dropUser = async (name) => {
    if (!confirm(t('usersModal.confirmDropUser', { name }))) return
    try {
      await api.dropUser(connId, name)
      if (selected === name) setSelected(null)
      load()
    } catch (e) {
      setError(t('usersModal.dropError', { message: String(e.message || e) }))
    }
  }

  const hasPrivilege = (db, priv) => {
    const upper = priv.toUpperCase()
    if (grants.some((g) => g.database === db && g.privilege.toUpperCase() === upper)) return true
    if (upper === 'ALL') return BASIC_PRIVILEGES.every((p) => grants.some((g) => g.database === db && g.privilege.toUpperCase() === p))
    return false
  }

  const togglePrivilege = async (db, priv, nextChecked) => {
    const key = `${db}|${priv}`
    setTogglingKey(key)
    setError(null)
    try {
      if (nextChecked) {
        await api.grantPrivilege(connId, selected, priv, db, '', '')
      } else {
        await api.revokePrivilege(connId, selected, priv, db, '', '')
      }
      if (grantsSupported) loadGrants(selected)
    } catch (e) {
      setError(t('usersModal.actionError', { message: String(e.message || e) }))
    } finally {
      setTogglingKey(null)
    }
  }

  const applyCustom = async (revoke) => {
    if (!customDb || !customPrivilege.trim()) return
    setCustomBusy(true)
    setActionMsg(null)
    setError(null)
    try {
      if (revoke) {
        await api.revokePrivilege(connId, selected, customPrivilege.trim(), customDb, '', '')
        setActionMsg(t('usersPanel.revokeSummary', { privileges: customPrivilege.trim(), user: selected, scope: customDb }))
      } else {
        await api.grantPrivilege(connId, selected, customPrivilege.trim(), customDb, '', '')
        setActionMsg(t('usersPanel.grantSummary', { privileges: customPrivilege.trim(), user: selected, scope: customDb }))
      }
      if (grantsSupported) loadGrants(selected)
    } catch (e) {
      setError(t('usersModal.actionError', { message: String(e.message || e) }))
    } finally {
      setCustomBusy(false)
    }
  }

  return (
    <div className="users-panel">
      <div className="users-panel-list">
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 10 }}>
          <div className="label" style={{ margin: 0 }}>
            {t('usersModal.title')}
          </div>
          <button className="btn btn-sm btn-icon" onClick={() => setShowCreate(true)}>
            <FiPlus size={12} /> {t('usersModal.newUser')}
          </button>
        </div>

        {error && <div className="error-text">{error}</div>}

        <div style={{ border: '1px solid var(--border)', borderRadius: 8, overflow: 'hidden' }}>
          {users.length === 0 && <div className="empty-hint small" style={{ padding: 14 }}>{t('usersModal.noUsers')}</div>}
          {users.map((u, i) => (
            <div
              key={u.name}
              onClick={() => setSelected(u.name)}
              className={`users-panel-row${u.name === selected ? ' active' : ''}`}
              style={{ borderTop: i === 0 ? 'none' : '1px solid var(--border)' }}
            >
              <span style={{ flex: 1, fontWeight: 500 }}>{u.name}</span>
              {u.superuser && <span className="badge">{t('usersModal.superuser')}</span>}
              <button
                className="btn btn-sm"
                title={t('common.delete')}
                onClick={(e) => {
                  e.stopPropagation()
                  dropUser(u.name)
                }}
              >
                <FiTrash2 size={12} />
              </button>
            </div>
          ))}
        </div>
      </div>

      <div className="users-panel-detail">
        {!selectedUser && <div className="empty-hint">{t('usersPanel.selectUserHint')}</div>}

        {selectedUser?.superuser && (
          <>
            <h3 style={{ marginBottom: 8 }}>{selectedUser.name}</h3>
            <div className="users-panel-summary">{t('usersPanel.superuserNote')}</div>
          </>
        )}

        {selectedUser && !selectedUser.superuser && (
          <>
            <h3 style={{ marginBottom: 2 }}>{selectedUser.name}</h3>
            {(selectedUser.roles || []).length > 0 && (
              <div style={{ fontSize: 11, color: 'var(--text-muted)', marginBottom: 10 }}>{(selectedUser.roles || []).join(', ')}</div>
            )}

            {!grantsSupported && <div className="users-panel-summary" style={{ marginBottom: 12 }}>{t('usersPanel.grantsNotSupported')}</div>}

            <div style={{ overflowX: 'auto' }}>
              <table style={{ width: '100%', fontSize: 12, borderCollapse: 'collapse' }}>
                <thead>
                  <tr>
                    <th style={{ textAlign: 'left', padding: '6px 8px', color: 'var(--text-muted)', fontWeight: 500 }}>{t('usersPanel.database')}</th>
                    {GRID_PRIVILEGES.map((p) => (
                      <th key={p} style={{ padding: '6px 8px', color: 'var(--text-muted)', fontWeight: 500 }}>
                        {p}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {databases.map((db) => (
                    <tr key={db} style={{ borderTop: '1px solid var(--border)' }}>
                      <td style={{ padding: '6px 8px' }}>{db}</td>
                      {GRID_PRIVILEGES.map((p) => {
                        const key = `${db}|${p}`
                        const checked = hasPrivilege(db, p)
                        const busy = togglingKey === key
                        return (
                          <td key={p} style={{ textAlign: 'center', padding: '6px 8px' }}>
                            {busy ? (
                              <FiLoader size={12} className="spin" />
                            ) : (
                              <input
                                type="checkbox"
                                checked={checked}
                                disabled={loadingGrants}
                                onChange={(e) => togglePrivilege(db, p, e.target.checked)}
                              />
                            )}
                          </td>
                        )
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div style={{ marginTop: 20, paddingTop: 16, borderTop: '1px solid var(--border)' }}>
              <label className="label">{t('usersPanel.customTitle')}</label>
              <div style={{ display: 'flex', gap: 8, marginBottom: 10 }}>
                <Select label={t('usersPanel.chooseDatabase')} className="input" style={{ marginBottom: 0, flex: 1 }} value={customDb} onChange={setCustomDb}>
                  <option value="">{t('usersPanel.chooseDatabase')}</option>
                  {databases.map((d) => (
                    <option key={d} value={d}>
                      {d}
                    </option>
                  ))}
                </Select>
                <input
                  className="input"
                  style={{ marginBottom: 0, flex: 2 }}
                  placeholder={t('usersPanel.customPrivilegePlaceholder')}
                  value={customPrivilege}
                  onChange={(e) => setCustomPrivilege(e.target.value)}
                />
              </div>
              <div style={{ display: 'flex', gap: 8 }}>
                <button className="btn btn-primary" style={{ flex: 1 }} disabled={customBusy || !customDb || !customPrivilege.trim()} onClick={() => applyCustom(false)}>
                  {t('usersModal.grant')}
                </button>
                <button className="btn" style={{ flex: 1 }} disabled={customBusy || !customDb || !customPrivilege.trim()} onClick={() => applyCustom(true)}>
                  {t('usersModal.revoke')}
                </button>
              </div>
              {actionMsg && <div className="success-text" style={{ marginTop: 10 }}>{actionMsg}</div>}
            </div>
          </>
        )}
      </div>

      {showCreate && (
        <CreateUserModal
          onSubmit={async (username, password) => {
            await api.createUser(connId, username, password)
            load()
          }}
          onClose={() => setShowCreate(false)}
        />
      )}
    </div>
  )
}
