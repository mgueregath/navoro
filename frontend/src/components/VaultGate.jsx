import { useState } from 'react'
import { api } from '../api'
import { useTranslation } from '../i18n'

export default function VaultGate({ mode, onDone }) {
  const { t } = useTranslation()
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const submit = async () => {
    setError('')
    setLoading(true)
    try {
      if (mode === 'setup') await api.vaultSetup(password)
      else await api.vaultUnlock(password)
      onDone()
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card">
        <h2 className="font-brand">{mode === 'setup' ? t('vaultGate.setupTitle') : t('vaultGate.unlockTitle')}</h2>
        <p>{mode === 'setup' ? t('vaultGate.setupSubtitle') : t('vaultGate.unlockSubtitle')}</p>
        <input
          className="input"
          type="password"
          autoFocus
          placeholder={t('vaultGate.passwordPlaceholder')}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
        {error && <div className="error-text">{error}</div>}
        <button className="btn btn-primary" style={{ width: '100%' }} disabled={loading} onClick={submit}>
          {loading ? t('common.loading') : t('vaultGate.continue')}
        </button>
      </div>
    </div>
  )
}
