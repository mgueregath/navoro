import { useState } from 'react'
import { api } from '../api'

export default function VaultGate({ mode, onDone }) {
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
        <h2 className="font-brand">{mode === 'setup' ? 'Crear contraseña maestra' : 'Desbloquear vault'}</h2>
        <p>
          {mode === 'setup'
            ? 'Esta contraseña cifra tus conexiones guardadas. No se puede recuperar si la olvidas.'
            : 'Ingresa tu contraseña maestra para ver tus conexiones.'}
        </p>
        <input
          className="input"
          type="password"
          autoFocus
          placeholder="Contraseña maestra"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
        {error && <div className="error-text">{error}</div>}
        <button className="btn btn-primary" style={{ width: '100%' }} disabled={loading} onClick={submit}>
          {loading ? 'Cargando…' : 'Continuar'}
        </button>
      </div>
    </div>
  )
}
