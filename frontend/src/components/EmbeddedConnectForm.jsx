import { useEffect, useState } from 'react'
import { api, config, normalizeType, defaultUser } from '../api'
import { useTranslation } from '../i18n'

export default function EmbeddedConnectForm({ onConnected }) {
  const { t } = useTranslation()
  const { session, dbType, path } = config
  const port = Number(config.port)
  const initialUser = defaultUser(normalizeType(dbType))
  const [user, setUser] = useState(initialUser)
  const [password, setPassword] = useState('')
  const [savedUser, setSavedUser] = useState(null)
  const [remember, setRemember] = useState(false)
  const [available, setAvailable] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('loading')
  // Empty usernames are valid for password-only engines.
  const useSaved = savedUser !== null && savedUser === user && password === ''

  useEffect(() => {
    let cancelled = false
    api.credentials.get(session, dbType, port)
      .then((credentials) => {
        if (cancelled || typeof credentials?.saved !== 'boolean') return
        setAvailable(true)
        if (credentials.saved) {
          setUser(credentials.user)
          setSavedUser(credentials.user)
          setRemember(true)
        }
      })
      .catch(() => {
        if (!cancelled) setAvailable(false)
      })
      .finally(() => {
        if (!cancelled) setBusy('')
      })
    return () => { cancelled = true }
  }, [session, dbType, port])

  const forget = async () => {
    setBusy('forgetting')
    setError('')
    try {
      await api.credentials.clear(session, dbType, port)
      setSavedUser(null)
      setRemember(false)
      if (useSaved) setUser(initialUser)
    } catch {
      setError(t('embeddedConnect.forgetFailed'))
    } finally {
      setBusy('')
    }
  }

  const connect = async (event) => {
    event.preventDefault()
    if (busy) return
    setBusy('connecting')
    setError('')
    try {
      const { connId, credentialsUpdated } = await api.connect({
        session, dbType, port, user, password, path, useSaved,
        remember: (remember || savedUser !== null) ? remember : undefined,
      })
      if (credentialsUpdated === false) {
        window.alert(t(remember ? 'embeddedConnect.saveFailed' : 'embeddedConnect.forgetFailed'))
      }
      onConnected(connId)
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="overlay embedded-login">
      <form className="overlay-card" onSubmit={connect} autoComplete="off" aria-busy={!!busy}>
        <h2 className="font-brand">{dbType}</h2>
        <p>{t('embeddedConnect.portLabel', { port })}</p>
        <label className="label" htmlFor="db-user">{t('common.username')}</label>
        <input id="db-user" className="input" autoFocus readOnly={!!busy} value={user} onChange={(e) => setUser(e.target.value)} />
        <label className="label" htmlFor="db-password">{t('common.password')}</label>
        <input
          id="db-password"
          className="input"
          type="password"
          readOnly={!!busy}
          value={password}
          placeholder={useSaved ? t('embeddedConnect.savedPassword') : ''}
          onChange={(e) => setPassword(e.target.value)}
        />
        <div className="embedded-credentials">
          <label className="chk-row">
            <input type="checkbox" disabled={!!busy || !available} checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            {t('embeddedConnect.rememberCredentials')}
          </label>
          {savedUser !== null && (
            <button type="button" className="btn btn-sm" disabled={!!busy} onClick={forget}>
              {t('embeddedConnect.forget')}
            </button>
          )}
        </div>
        {!busy && !available && <p role="status">{t('embeddedConnect.unavailable')}</p>}
        {error && <div className="error-text" role="alert">{error}</div>}
        <button type="submit" className="btn btn-primary" style={{ width: '100%' }} disabled={!!busy}>
          {busy === 'connecting' ? t('embeddedConnect.connecting') : busy ? t('common.loading') : t('common.connect')}
        </button>
      </form>
    </div>
  )
}
