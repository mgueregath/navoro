import { useEffect, useState } from 'react'
import { api, config, normalizeType, defaultUser } from '../api'
import { useTranslation } from '../i18n'

export default function EmbeddedConnectForm({ onConnected }) {
  const { t } = useTranslation()
  const { session, dbType, port, path } = config
  const nt = normalizeType(dbType)
  const [user, setUser] = useState('')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(false)
  const [error, setError] = useState('')
  const [connecting, setConnecting] = useState(false)

  useEffect(() => {
    api
      .credentials.get(dbType, port)
      .then((c) => {
        if (c && c.user) {
          setUser(c.user)
          setRemember(true)
        } else {
          setUser(defaultUser(nt))
        }
        if (c && c.password) setPassword(c.password)
      })
      .catch(() => setUser(defaultUser(nt)))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const connect = async () => {
    setConnecting(true)
    setError('')
    try {
      const { connId } = await api.connect({ session, dbType, port: Number(port), user, password, path })
      if (remember) api.credentials.save(dbType, port, user, password).catch(() => {})
      else api.credentials.clear(dbType, port).catch(() => {})
      onConnected(connId)
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setConnecting(false)
    }
  }

  return (
    <div className="overlay" style={{ background: 'var(--bg)', position: 'static', height: '100%' }}>
      <div className="overlay-card">
        <h2 className="font-brand">{dbType}</h2>
        <p>{t('embeddedConnect.portLabel', { port })}</p>
        <label className="label">{t('common.username')}</label>
        <input className="input" autoFocus value={user} onChange={(e) => setUser(e.target.value)} />
        <label className="label">{t('common.password')}</label>
        <input
          className="input"
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && connect()}
        />
        <label className="chk-row">
          <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
          {t('embeddedConnect.rememberCredentials')}
        </label>
        {error && <div className="error-text">{error}</div>}
        <button className="btn btn-primary" style={{ width: '100%' }} disabled={connecting} onClick={connect}>
          {connecting ? t('embeddedConnect.connecting') : t('common.connect')}
        </button>
      </div>
    </div>
  )
}
