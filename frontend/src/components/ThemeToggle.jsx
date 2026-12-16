import { useTheme } from '../hooks/useTheme'
import { useTranslation } from '../i18n'

export default function ThemeToggle() {
  const { theme, toggle } = useTheme()
  const { t } = useTranslation()
  return (
    <button className="btn" onClick={toggle} title={t('themeToggle.title')}>
      {theme === 'light' ? '🌙' : '☀️'}
    </button>
  )
}
