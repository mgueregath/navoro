import { useEffect, useState } from 'react'
import { FiRefreshCw, FiX } from 'react-icons/fi'
import { api } from '../api'
import { useTranslation } from '../i18n'

const POLL_MS = 4000

// Sessions/processes active on the CONNECTED DATABASE ENGINE's own server
// (pg_stat_activity, SHOW PROCESSLIST, CLIENT LIST, ...) — an entirely
// different concept from navoro's own open connections. Killing one here
// affects real client work that may not even belong to navoro.
export default function SessionsMonitor({ connId, onClose }) {
  const { t } = useTranslation()
  const [sessions, setSessions] = useState([])
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(false)

  const load = () => {
    setLoading(true)
    api
      .listSessions(connId)
      .then(setSessions)
      .catch((e) => setError(String(e.message || e)))
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    load()
    const iv = setInterval(load, POLL_MS)
    return () => clearInterval(iv)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connId])

  const kill = async (id) => {
    if (!confirm(t('sessionsMonitor.confirmKill', { id }))) return
    try {
      await api.killSession(connId, id)
      load()
    } catch (e) {
      setError(t('sessionsMonitor.killError', { message: String(e.message || e) }))
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 760, maxWidth: '92vw' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
          <h2 className="font-brand">{t('sessionsMonitor.title')}</h2>
          <button className="btn btn-sm" onClick={load} disabled={loading} title={t('sessionsMonitor.refresh')}>
            <FiRefreshCw size={12} className={loading ? 'spin' : ''} />
          </button>
        </div>
        <p>{t('sessionsMonitor.subtitle')}</p>

        {error && <div className="error-text">{error}</div>}

        <div style={{ maxHeight: '60vh', overflow: 'auto' }}>
          <table className="font-mono" style={{ width: '100%', fontSize: 11, borderCollapse: 'collapse' }}>
            <thead>
              <tr style={{ textAlign: 'left', color: 'var(--text-muted)' }}>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colId')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colUser')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colClient')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colDatabase')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colState')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colDuration')}</th>
                <th style={{ padding: '4px 8px' }}>{t('sessionsMonitor.colQuery')}</th>
                <th style={{ padding: '4px 8px' }}></th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((s) => (
                <tr key={s.id} style={{ borderTop: '1px solid var(--border)' }}>
                  <td style={{ padding: '4px 8px' }}>{s.id}</td>
                  <td style={{ padding: '4px 8px' }}>{s.user}</td>
                  <td style={{ padding: '4px 8px' }}>{s.client}</td>
                  <td style={{ padding: '4px 8px' }}>{s.database}</td>
                  <td style={{ padding: '4px 8px' }}>{s.state}</td>
                  <td style={{ padding: '4px 8px' }}>{s.durationMs != null ? `${(s.durationMs / 1000).toFixed(1)}s` : ''}</td>
                  <td style={{ padding: '4px 8px', maxWidth: 280, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={s.query}>
                    {s.query}
                  </td>
                  <td style={{ padding: '4px 8px' }}>
                    <button className="btn btn-sm" title={t('sessionsMonitor.kill')} onClick={() => kill(s.id)}>
                      <FiX size={12} />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {sessions.length === 0 && <div className="empty-hint small" style={{ marginTop: 10 }}>{t('sessionsMonitor.noSessions')}</div>}
        </div>

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn" style={{ flex: 1 }} onClick={onClose}>
            {t('common.close')}
          </button>
        </div>
      </div>
    </div>
  )
}
