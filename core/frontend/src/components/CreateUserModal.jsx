import { useState } from 'react'
import { useTranslation } from '../i18n'

// Small dedicated modal for the one rarely-used action of creating a new
// engine-level user (username + password) — kept out of UsersModal's main
// view so that view can stay focused on the list + permission assignment.
export default function CreateUserModal({ onSubmit, onClose }) {
  const { t } = useTranslation()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)

  const submit = async () => {
    if (!username.trim()) {
      setError(t('namePrompt.required'))
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onSubmit(username.trim(), password)
      onClose()
    } catch (e) {
      setError(t('namePrompt.createError', { message: String(e.message || e) }))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 380 }}>
        <h2 className="font-brand">{t('usersModal.newUser')}</h2>
        <label className="label">{t('usersModal.username')}</label>
        <input className="input" autoFocus value={username} onChange={(e) => setUsername(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && submit()} />
        <label className="label">{t('usersModal.password')}</label>
        <input
          className="input"
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
        {error && (
          <div className="empty-hint small" style={{ marginTop: 6, color: 'var(--danger, #e05252)' }}>
            {error}
          </div>
        )}
        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn" style={{ flex: 1 }} onClick={onClose} disabled={busy}>
            {t('common.cancel')}
          </button>
          <button className="btn btn-primary" style={{ flex: 1 }} onClick={submit} disabled={busy}>
            {busy ? t('namePrompt.creating') : t('common.create')}
          </button>
        </div>
      </div>
    </div>
  )
}
