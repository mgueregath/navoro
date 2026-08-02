import { useEffect, useState } from 'react'
import { api } from '../api'
import { useTranslation } from '../i18n'
import Logo from './Logo'
import codeffeineLogoSrc from '../assets/codeffeine-logo.png'

// "Acerca de" dialog for standalone builds: identifies the app, its
// version, who builds it, and lets the user trigger the in-app updater
// (see app_update.go / main.go's github.Updater) without hunting for a
// menu item.
export default function AboutModal({ onClose }) {
  const { t } = useTranslation()
  const [version, setVersion] = useState(null)
  const [status, setStatus] = useState('idle') // idle | checking | done | error
  const [error, setError] = useState(null)

  useEffect(() => {
    api
      .appVersion()
      .then((r) => setVersion(r.version))
      .catch(() => setVersion(null))
  }, [])

  const checkForUpdates = async () => {
    setStatus('checking')
    setError(null)
    try {
      await api.checkForUpdates()
      setStatus('done')
    } catch (e) {
      setStatus('error')
      setError(String(e.message || e))
    }
  }

  return (
    <div className="overlay" onClick={onClose}>
      <div className="overlay-card about-card" onClick={(e) => e.stopPropagation()}>
        <div className="about-brand">
          <Logo height={34} />
        </div>
        <p className="about-tagline">{t('about.tagline')}</p>
        <div className="about-version">{version ? t('about.version', { version }) : ' '}</div>

        <button className="btn btn-primary about-update-btn" onClick={checkForUpdates} disabled={status === 'checking'}>
          {status === 'checking' ? t('about.checking') : t('about.checkForUpdates')}
        </button>
        {status === 'done' && <div className="about-update-status ok">{t('about.updateWindowOpened')}</div>}
        {status === 'error' && <div className="about-update-status error">{error}</div>}

        <div className="about-divider" />

        <div className="about-developer">
          <span>{t('about.developedBy')}</span>
          <strong>Mirko Gueregat</strong>
        </div>
        <div className="about-codeffeine">
          <img src={codeffeineLogoSrc} alt="Codeffeine" className="about-codeffeine-logo" />
        </div>

        <button className="btn about-close-btn" onClick={onClose}>
          {t('common.close')}
        </button>
      </div>
    </div>
  )
}
