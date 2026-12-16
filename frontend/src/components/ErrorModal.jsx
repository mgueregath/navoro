import { useTranslation } from '../i18n'

// Blocking error dialog — used instead of alert()/inline banners so an
// error always reads as a deliberate, dismissible message rather than a
// stray line of text competing with the rest of the UI.
export default function ErrorModal({ title, message, onClose }) {
  const { t } = useTranslation()
  return (
    <div className="overlay" onClick={onClose}>
      <div className="overlay-card" style={{ width: 380 }} onClick={(e) => e.stopPropagation()}>
        <h2 className="font-brand">{title || t('common.error')}</h2>
        <p style={{ color: 'var(--error)', marginBottom: 16 }}>{message}</p>
        <button className="btn btn-primary" style={{ width: '100%' }} onClick={onClose}>
          {t('common.close')}
        </button>
      </div>
    </div>
  )
}
