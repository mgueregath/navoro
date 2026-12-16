import { FiMoon, FiSun } from 'react-icons/fi'
import { useTheme } from '../hooks/useTheme'
import { useTranslation } from '../i18n'

export default function ThemeToggle() {
  const { theme, toggle } = useTheme()
  const { t } = useTranslation()
  const Icon = theme === 'light' ? FiMoon : FiSun
  return (
    <button className="btn" onClick={toggle} title={t('themeToggle.title')}>
      <Icon aria-hidden="true" />
    </button>
  )
}
