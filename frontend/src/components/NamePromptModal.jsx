import { useState } from 'react'
import { useTranslation } from '../i18n'

// Generic "type a name and submit" dialog, reused for creating a database,
// schema, or KV container/collection — the only input any of those need.
export default function NamePromptModal({ title, label, placeholder, onSubmit, onClose }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)

  const submit = async () => {
    const trimmed = name.trim()
    if (!trimmed) {
      setError(t('namePrompt.required'))
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onSubmit(trimmed)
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
        <h2 className="font-brand">{title}</h2>
        <label className="label">{label || t('namePrompt.name')}</label>
        <input
          className="input"
          autoFocus
          value={name}
          placeholder={placeholder}
          onChange={(e) => setName(e.target.value)}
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
