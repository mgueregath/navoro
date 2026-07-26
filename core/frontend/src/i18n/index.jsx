import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import es from './es'

// Register additional languages here (e.g. `en: enDict`) once translated —
// everything else (provider, hook, {{placeholder}} interpolation) already
// supports it.
const dictionaries = { es }
const DEFAULT_LOCALE = 'es'
const STORAGE_KEY = 'navoro:locale'

const I18nContext = createContext({
  locale: DEFAULT_LOCALE,
  locales: Object.keys(dictionaries),
  t: (key) => key,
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

  const t = useCallback(
    (key, vars) => {
      let str = dictionaries[locale]?.[key] ?? dictionaries[DEFAULT_LOCALE][key] ?? key
      if (vars) {
        for (const [k, v] of Object.entries(vars)) str = str.replaceAll(`{{${k}}}`, v)
      }
      return str
    },
    [locale],
  )

  const value = useMemo(() => ({ locale, locales: Object.keys(dictionaries), t, setLocale }), [locale, t, setLocale])

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useTranslation() {
  return useContext(I18nContext)
}
