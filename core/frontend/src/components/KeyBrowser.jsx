import { useEffect, useState } from 'react'
import { api } from '../api'
import { useTranslation } from '../i18n'

export default function KeyBrowser({ workspace, onDisconnect }) {
  const { t } = useTranslation()
  const { connId, label } = workspace
  const [databases, setDatabases] = useState(['0'])
  const [database, setDatabase] = useState('0')
  const [pattern, setPattern] = useState('*')
  const [keys, setKeys] = useState([])
  const [selectedKey, setSelectedKey] = useState(null)
  const [value, setValue] = useState(null)
  const [editValue, setEditValue] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    api
      .kvDatabases(connId)
      .then((dbs) => setDatabases(dbs && dbs.length ? dbs : ['0']))
      .catch(() => {})
  }, [connId])

  const loadKeys = () => {
    setLoading(true)
    api
      .kvKeys(connId, database, pattern)
      .then((ks) => setKeys(ks || []))
      .catch((e) => setError(String(e.message || e)))
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    loadKeys()
    setSelectedKey(null)
    setValue(null)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connId, database])

  const openKey = (key) => {
    setSelectedKey(key)
    setError('')
    api
      .kvGetValue(connId, database, key)
      .then((v) => {
        setValue(v)
        setEditValue(v.type === 'string' ? v.value : '')
      })
      .catch((e) => setError(String(e.message || e)))
  }

  const saveValue = async () => {
    try {
      await api.kvSetValue(connId, database, selectedKey, editValue)
      openKey(selectedKey)
    } catch (e) {
      setError(String(e.message || e))
    }
  }

  const deleteKey = async (key) => {
    if (!confirm(t('keyBrowser.confirmDeleteKey', { key }))) return
    try {
      await api.kvDeleteKey(connId, database, key)
      if (selectedKey === key) {
        setSelectedKey(null)
        setValue(null)
      }
      loadKeys()
    } catch (e) {
      setError(String(e.message || e))
    }
  }

  return (
    <div className="workspace">
      <div className="topbar">
        <div className="topbar-conn">
          <span className="topbar-dot" />
          <span className="font-brand" style={{ fontWeight: 600 }}>
            {label}
          </span>
          <span className="topbar-type">redis</span>
        </div>
        <select className="input topbar-dbsel" value={database} onChange={(e) => setDatabase(e.target.value)}>
          {databases.map((d) => (
            <option key={d} value={d}>
              db{d}
            </option>
          ))}
        </select>
        <input
          className="input"
          style={{ width: 220, margin: 0 }}
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && loadKeys()}
          placeholder={t('keyBrowser.patternPlaceholder')}
        />
        <button className="btn" onClick={loadKeys} disabled={loading}>
          {loading ? t('keyBrowser.searching') : t('keyBrowser.searchButton')}
        </button>
        <div style={{ flex: 1 }} />
        {onDisconnect && (
          <button className="btn" onClick={onDisconnect}>
            {t('common.disconnect')}
          </button>
        )}
      </div>

      <div className="kv-body">
        <div className="kv-keys">
          {keys.length === 0 && <div className="empty-hint small">{t('keyBrowser.noResults')}</div>}
          {keys.map((k) => (
            <div key={k} className={`kv-key${selectedKey === k ? ' active' : ''}`} onClick={() => openKey(k)}>
              <span className="kv-key-name">{k}</span>
              <span
                className="kv-key-del"
                onClick={(e) => {
                  e.stopPropagation()
                  deleteKey(k)
                }}
              >
                ✕
              </span>
            </div>
          ))}
        </div>
        <div className="kv-value">
          {!selectedKey && <div className="empty-hint">{t('keyBrowser.selectKeyHint')}</div>}
          {selectedKey && value && (
            <>
              <div className="kv-value-meta">
                <span className="badge">{value.type}</span>
                <span>{selectedKey}</span>
                <span style={{ color: 'var(--text-muted)' }}>
                  {value.ttl === -1
                    ? t('keyBrowser.noExpiration')
                    : value.ttl === -2
                      ? t('keyBrowser.doesNotExist')
                      : t('keyBrowser.ttl', { seconds: value.ttl })}
                </span>
              </div>
              {value.type === 'string' ? (
                <>
                  <textarea className="font-mono kv-value-editor" value={editValue} onChange={(e) => setEditValue(e.target.value)} />
                  <button className="btn btn-primary" onClick={saveValue}>
                    {t('common.save')}
                  </button>
                </>
              ) : (
                <pre className="font-mono kv-value-pre">{JSON.stringify(JSON.parse(value.value || 'null'), null, 2)}</pre>
              )}
            </>
          )}
          {error && <div className="error-text">{error}</div>}
        </div>
      </div>
    </div>
  )
}
