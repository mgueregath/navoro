import { useState } from 'react'
import { api, TYPE_LABEL } from '../api'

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
const DATABASE_FIELD_LABEL = {
  oracle: 'Servicio (service name)',
  firebird: 'Ruta del archivo de base de datos',
  snowflake: 'Base de datos inicial',
  influxdb2: 'Organización (org)',
}
// Snowflake is reached by account identifier over HTTPS, not host:port.
const HOST_LABEL = { snowflake: 'Cuenta (account identifier)' }

export default function ConnectionModal({ onClose, onSaved }) {
  const [name, setName] = useState('')
  const [dbType, setDbType] = useState('postgresql')
  const [host, setHost] = useState('')
  const [port, setPort] = useState(String(DEFAULT_PORTS.postgresql))
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [path, setPath] = useState('')
  const [useTunnel, setUseTunnel] = useState(false)
  const [tHost, setTHost] = useState('')
  const [tPort, setTPort] = useState('22')
  const [tUser, setTUser] = useState('')
  const [tAuth, setTAuth] = useState('password')
  const [tPass, setTPass] = useState('')
  const [tKey, setTKey] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  const isSqlite = dbType === 'sqlite'
  const isSnowflake = dbType === 'snowflake'
  const needsDatabaseField = NEEDS_DATABASE_FIELD.has(dbType)

  const onTypeChange = (t) => {
    setDbType(t)
    if (t !== 'sqlite' && DEFAULT_PORTS[t]) setPort(String(DEFAULT_PORTS[t]))
  }

  const submit = async () => {
    setError('')
    const body = { name: name || `${dbType} connection`, dbType }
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
    setSaving(true)
    try {
      await api.createConnection(body)
      onSaved()
    } catch (e) {
      setError(String(e.message || e))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 400 }}>
        <h2 className="font-brand">Nueva conexión</h2>
        <p>Se guarda cifrada con tu contraseña maestra.</p>

        <label className="label">Nombre</label>
        <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Producción" />

        <label className="label">Tipo</label>
        <select className="input" value={dbType} onChange={(e) => onTypeChange(e.target.value)}>
          {Object.entries(TYPE_LABEL).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>

        {isSqlite ? (
          <>
            <label className="label">Ruta del archivo .db</label>
            <input className="input" value={path} onChange={(e) => setPath(e.target.value)} placeholder="/ruta/a/archivo.db" />
          </>
        ) : (
          <>
            <label className="label">{HOST_LABEL[dbType] || 'Host'}</label>
            <input
              className="input"
              value={host}
              onChange={(e) => setHost(e.target.value)}
              placeholder={isSnowflake ? 'miempresa-mi_cuenta' : '127.0.0.1'}
            />
            {!isSnowflake && (
              <>
                <label className="label">Puerto</label>
                <input className="input" type="number" value={port} onChange={(e) => setPort(e.target.value)} />
              </>
            )}
            {needsDatabaseField && (
              <>
                <label className="label">{DATABASE_FIELD_LABEL[dbType]}</label>
                <input className="input" value={path} onChange={(e) => setPath(e.target.value)} />
              </>
            )}
            <label className="label">Usuario</label>
            <input className="input" value={username} onChange={(e) => setUsername(e.target.value)} />
            <label className="label">Contraseña</label>
            <input className="input" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />

            {!isSnowflake && (
              <label className="chk-row">
                <input type="checkbox" checked={useTunnel} onChange={(e) => setUseTunnel(e.target.checked)} />
                Usar túnel SSH
              </label>
            )}
            {useTunnel && !isSnowflake && (
              <div style={{ borderTop: '1px solid var(--border)', paddingTop: 10, marginBottom: 10 }}>
                <label className="label">SSH Host</label>
                <input className="input" value={tHost} onChange={(e) => setTHost(e.target.value)} />
                <label className="label">SSH Puerto</label>
                <input className="input" type="number" value={tPort} onChange={(e) => setTPort(e.target.value)} />
                <label className="label">SSH Usuario</label>
                <input className="input" value={tUser} onChange={(e) => setTUser(e.target.value)} />
                <label className="label">Autenticación</label>
                <select className="input" value={tAuth} onChange={(e) => setTAuth(e.target.value)}>
                  <option value="password">Contraseña</option>
                  <option value="private_key">Llave privada</option>
                </select>
                {tAuth === 'password' ? (
                  <input className="input" type="password" placeholder="SSH Contraseña" value={tPass} onChange={(e) => setTPass(e.target.value)} />
                ) : (
                  <input className="input" placeholder="Ruta de la llave privada" value={tKey} onChange={(e) => setTKey(e.target.value)} />
                )}
              </div>
            )}
          </>
        )}

        {error && <div className="error-text">{error}</div>}
        <div style={{ display: 'flex', gap: 8, marginTop: 6 }}>
          <button className="btn btn-primary" style={{ flex: 1 }} disabled={saving} onClick={submit}>
            {saving ? 'Guardando…' : 'Guardar'}
          </button>
          <button className="btn" onClick={onClose}>
            Cancelar
          </button>
        </div>
      </div>
    </div>
  )
}
