export default function QueryEditor({ value, onChange, onRun, running }) {
  const onKeyDown = (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault()
      onRun()
    }
  }
  return (
    <textarea
      className="font-mono sql-editor"
      spellCheck={false}
      placeholder={'-- Escribe tu SQL aquí\n-- SELECT * FROM tabla LIMIT 100'}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onKeyDown={onKeyDown}
      disabled={running}
    />
  )
}
