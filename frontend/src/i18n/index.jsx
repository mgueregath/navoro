import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import es from './es'

// Register additional languages here (e.g. `en: enDict`) once translated —
// everything else (provider, hook, {{placeholder}} interpolation) already
// supports it.
const dictionaries = { es }
const DEFAULT_LOCALE = 'es'
const STORAGE_KEY = 'navoro:locale'

function translate(locale, key, vars) {
  const message = dictionaries[locale]?.[key] ?? dictionaries[DEFAULT_LOCALE][key]
  if (typeof message !== 'string') {
    console.warn('[i18n] Missing translation', { locale, key })
    return dictionaries[DEFAULT_LOCALE]['common.missingTranslation']
  }
  if (!vars) return message
  return message.replace(/{{(\w+)}}/g, (token, name) => Object.hasOwn(vars, name) ? vars[name] : token)
}

const I18nContext = createContext({
  locale: DEFAULT_LOCALE,
  locales: Object.keys(dictionaries),
  t: (key, vars) => translate(DEFAULT_LOCALE, key, vars),
  setLocale: () => {},
})

export function I18nProvider({ children }) {
  const [locale, setLocaleState] = useState(() => {
    const stored = localStorage.getItem(STORAGE_KEY)
    return stored && dictionaries[stored] ? stored : DEFAULT_LOCALE
  })

  const setLocale = useCallback((l) => {
    if (!dictionaries[l]) return
    setLocaleState(l)
    localStorage.setItem(STORAGE_KEY, l)
  }, [])

  const t = useCallback((key, vars) => translate(locale, key, vars), [locale])

  const value = useMemo(() => ({ locale, locales: Object.keys(dictionaries), t, setLocale }), [locale, t, setLocale])

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useTranslation() {
  return useContext(I18nContext)
}
