import { useState } from 'react'
import { FiZap, FiLoader } from 'react-icons/fi'
import { api, TYPE_LABEL } from '../api'
import Select from './Select'
import { useTranslation } from '../i18n'

const DEFAULT_PORTS = {
  postgresql: 5432,
  cockroach: 26257,
  mysql: 3306,
  sqlserver: 1433,
  oracle: 1521,
  clickhouse: 9000,
  firebird: 3050,
  redis: 6379,
  cassandra: 9042,
  questdb: 8812,
  influxdb3: 8181,
  influxdb2: 8086,
  neo4j: 7687,
  elasticsearch: 9200,
  mongodb: 27017,
}

// Engines where ConnParams.Database (sent on the wire as "path", the same
// field sqlite uses — see vault.DBConnection.Path in vault/store.go) is
// required: a single fixed database/service per connection, not something
// browsable via ListDatabases.
const NEEDS_DATABASE_FIELD = new Set(['oracle', 'firebird', 'snowflake', 'influxdb2'])
const DATABASE_FIELD_LABEL_KEY = {
  oracle: 'connectionModal.dbFieldOracle',
  firebird: 'connectionModal.dbFieldFirebird',
  snowflake: 'connectionModal.dbFieldSnowflake',
  influxdb2: 'connectionModal.dbFieldInfluxdb2',
}

// initial: an existing saved connection (from api.listConnections) to edit
// in place instead of creating a new one. Its password fields always come
// back redacted (see vault/store.go Store.List) — leaving the password
// inputs blank on edit keeps the previously stored password, only
// overwriting it if the user types a new one.
export default function ConnectionModal({ onClose, onSaved, initial }) {
  const { t } = useTranslation()
  const isEditing = !!initial
  const [name, setName] = useState(initial?.name || '')
  const [dbType, setDbType] = useState(initial?.dbType || 'postgresql')
  const [host, setHost] = useState(initial?.host || '')
  const [port, setPort] = useState(String(initial?.port || DEFAULT_PORTS.postgresql))
  const [username, setUsername] = useState(initial?.username || '')
  const [password, setPassword] = useState('')
  const [path, setPath] = useState(initial?.path || '')
  const [useTunnel, setUseTunnel] = useState(!!initial?.sshTunnel)
  const [tHost, setTHost] = useState(initial?.sshTunnel?.host || '')
  const [tPort, setTPort] = useState(String(initial?.sshTunnel?.port || '22'))
  const [tUser, setTUser] = useState(initial?.sshTunnel?.username || '')
  const [tAuth, setTAuth] = useState(initial?.sshTunnel?.authType || 'password')
  const [tPass, setTPass] = useState('')
  const [tKey, setTKey] = useState(initial?.sshTunnel?.privateKeyPath || '')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState(null) // {ok, message} | null

  const isSqlite = dbType === 'sqlite'
  const isSnowflake = dbType === 'snowflake'
  const needsDatabaseField = NEEDS_DATABASE_FIELD.has(dbType)
  // Editing an existing connection redacts its stored password (see the
  // comment above) — testing would silently send an empty password unless
  // the user re-enters it, which reads as a false negative rather than an
  // obvious "you need to retype this" cue.
  const needsPasswordToTest = isEditing && !isSqlite && !password

  const onTypeChange = (type) => {
    setDbType(type)
    if (type !== 'sqlite' && DEFAULT_PORTS[type]) setPort(String(DEFAULT_PORTS[type]))
  }

  const buildBody = () => {
    const body = { name: name || `${dbType} connection`, dbType }
    if (isEditing) body.id = initial.id
    if (isSqlite) {
      body.path = path
    } else {
      body.host = host
      body.port = isSnowflake ? 0 : parseInt(port, 10) || 0
      body.username = username
      body.password = password
      if (needsDatabaseField) body.path = path
      if (useTunnel) {
        body.sshTunnel = {
          host: tHost,
          port: parseInt(tPort, 10) || 22,
          username: tUser,
          authType: tAuth,
          password: tAuth === 'password' ? tPass : undefined,
          privateKeyPath: tAuth === 'private_key' ? tKey : undefined,
        }
      }
    }
    return body
  }

  const submit = async () => {
    setError('')
    const body = buildBody()
    // Editing: omit password fields entirely (not as '') when left blank,
    // so the backend keeps what's already stored instead of wiping it.
    if (isEditing && !password) delete body.password
    if (isEditing && body.sshTunnel && !tPass && tAuth === 'password') delete body.sshTunnel.password
    setSaving(true)
    try {
      if (isEditing) await api.updateConnection(body)
      else await api.createConnection(body)
      onSaved()
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setSaving(false)
    }
  }

  const testConnection = async () => {
    setTestResult(null)
    setTesting(true)
    try {
      await api.testConnectionParams(buildBody())
      setTestResult({ ok: true, message: t('connectionModal.testSuccess') })
    } catch (e) {
      setTestResult({ ok: false, message: String(e.message || e) })
    } finally {
      setTesting(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 400 }}>
        <h2 className="font-brand">{isEditing ? t('connectionModal.editTitle') : t('connectionModal.newTitle')}</h2>
        <p>{t('connectionModal.subtitle')}</p>

        <label className="label">{t('connectionModal.name')}</label>
        <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder={t('connectionModal.namePlaceholder')} />

        <label className="label">{t('connectionModal.type')}</label>
        <Select label={t('connectionModal.type')} className="input" value={dbType} onChange={onTypeChange}>
          {Object.entries(TYPE_LABEL).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>

        {isSqlite ? (
          <>
            <label className="label">{t('connectionModal.sqlitePath')}</label>
            <input className="input" value={path} onChange={(e) => setPath(e.target.value)} placeholder={t('connectionModal.sqlitePathPlaceholder')} />
          </>
        ) : (
          <>
            <label className="label">{isSnowflake ? t('connectionModal.snowflakeAccount') : t('connectionModal.host')}</label>
            <input
              className="input"
              value={host}
              onChange={(e) => setHost(e.target.value)}
              placeholder={isSnowflake ? t('connectionModal.snowflakeAccountPlaceholder') : t('connectionModal.hostPlaceholder')}
            />
            {!isSnowflake && (
              <>
                <label className="label">{t('connectionModal.port')}</label>
                <input className="input" type="number" value={port} onChange={(e) => setPort(e.target.value)} />
              </>
            )}
            {needsDatabaseField && (
              <>
                <label className="label">{t(DATABASE_FIELD_LABEL_KEY[dbType])}</label>
                <input className="input" value={path} onChange={(e) => setPath(e.target.value)} />
              </>
            )}
            <label className="label">{t('common.username')}</label>
            <input className="input" value={username} onChange={(e) => setUsername(e.target.value)} />
            <label className="label">{t('common.password')}</label>
            <input
              className="input"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={isEditing ? t('connectionModal.passwordKeepPlaceholder') : ''}
            />

            {!isSnowflake && (
              <label className="chk-row">
                <input type="checkbox" checked={useTunnel} onChange={(e) => setUseTunnel(e.target.checked)} />
                {t('connectionModal.useSshTunnel')}
              </label>
            )}
            {useTunnel && !isSnowflake && (
              <div style={{ borderTop: '1px solid var(--border)', paddingTop: 10, marginBottom: 10 }}>
                <label className="label">{t('connectionModal.sshHost')}</label>
                <input className="input" value={tHost} onChange={(e) => setTHost(e.target.value)} />
                <label className="label">{t('connectionModal.sshPort')}</label>
                <input className="input" type="number" value={tPort} onChange={(e) => setTPort(e.target.value)} />
                <label className="label">{t('connectionModal.sshUsername')}</label>
                <input className="input" value={tUser} onChange={(e) => setTUser(e.target.value)} />
                <label className="label">{t('connectionModal.authentication')}</label>
                <Select label={t('connectionModal.authentication')} className="input" value={tAuth} onChange={setTAuth}>
                  <option value="password">{t('common.password')}</option>
                  <option value="private_key">{t('connectionModal.privateKey')}</option>
                </Select>
                {tAuth === 'password' ? (
                  <input
                    className="input"
                    type="password"
                    placeholder={isEditing ? t('connectionModal.sshPasswordKeepPlaceholder') : t('connectionModal.sshPasswordPlaceholder')}
                    value={tPass}
                    onChange={(e) => setTPass(e.target.value)}
                  />
                ) : (
                  <input
                    className="input"
                    placeholder={t('connectionModal.privateKeyPathPlaceholder')}
                    value={tKey}
                    onChange={(e) => setTKey(e.target.value)}
                  />
                )}
              </div>
            )}
          </>
        )}

        {needsPasswordToTest && <div className="empty-hint small" style={{ marginBottom: 6 }}>{t('connectionModal.needsPasswordToTest')}</div>}
        {testResult && (
          <div className={`test-result-banner${testResult.ok ? ' ok' : ' fail'}`}>{testResult.message}</div>
        )}
        {error && <div className="error-text">{error}</div>}

        <div style={{ display: 'flex', justifyContent: 'center', marginBottom: 8 }}>
          <button className="btn btn-icon btn-sm" disabled={testing || needsPasswordToTest} onClick={testConnection}>
            {testing ? <FiLoader size={11} className="spin" /> : <FiZap size={11} />}
            {testing ? t('connectionModal.testing') : t('common.testConnection')}
          </button>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <button className="btn btn-primary" style={{ flex: 1 }} disabled={saving} onClick={submit}>
            {saving ? t('connectionModal.saving') : isEditing ? t('connectionModal.saveChanges') : t('common.save')}
          </button>
          <button className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
        </div>
      </div>
    </div>
  )
}
