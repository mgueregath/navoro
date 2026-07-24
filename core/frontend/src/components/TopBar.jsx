export default function TopBar({ label, dbType, databases, currentDb, onDbChange, onRun, running, onDisconnect }) {
  return (
    <div className="topbar">
      <div className="topbar-conn">
        <span className="topbar-dot" />
        <span className="font-brand" style={{ fontWeight: 600 }}>
          {label}
        </span>
        {dbType && <span className="topbar-type">{dbType}</span>}
      </div>

      <select className="input topbar-dbsel" value={currentDb || ''} onChange={(e) => onDbChange(e.target.value)}>
        <option value="">— base de datos —</option>
        {databases.map((d) => (
          <option key={d} value={d}>
            {d}
          </option>
        ))}
      </select>

      <div style={{ flex: 1 }} />
      <span className="topbar-hint">Ctrl+Enter</span>
      <button className="btn btn-primary" onClick={onRun} disabled={running}>
        ▶ {running ? 'Ejecutando…' : 'Ejecutar'}
      </button>
      {onDisconnect && (
        <button className="btn" onClick={onDisconnect}>
          Desconectar
        </button>
      )}
    </div>
  )
}
