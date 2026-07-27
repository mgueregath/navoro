import { useTranslation } from '../i18n'
import UsersPanel from './UsersPanel'

// Thin overlay shell around UsersPanel for engines whose main area has no
// tab bar to host a tool tab in (KeyBrowser — Mongo/Redis/Elasticsearch).
// Workspace-backed engines get the same panel as a full tab instead (see
// Workspace.jsx's newToolTab) rather than a blocking modal.
export default function UsersModal({ connId, onClose }) {
  const { t } = useTranslation()
  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 860, maxWidth: '94vw', height: '80vh', display: 'flex', flexDirection: 'column' }}>
        <h2 className="font-brand">{t('usersModal.title')}</h2>
        <p>{t('usersModal.subtitle')}</p>
        <div style={{ flex: 1, minHeight: 0, display: 'flex', border: '1px solid var(--border)', borderRadius: 8 }}>
          <UsersPanel connId={connId} />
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
