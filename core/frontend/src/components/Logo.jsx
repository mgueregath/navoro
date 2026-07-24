// The isotype: a stroke-only "N" inside a navy circle, with three teal dots
// stacked vertically to its right (see Design navoro.pdf, "Logo y
// variantes"). monochrome drops the navy circle and renders everything in
// white, for placement on dark surfaces that aren't the app's own navy.
export function LogoMark({ size = 28, monochrome = false }) {
  const dot = monochrome ? '#fff' : 'var(--teal)'
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg">
      {!monochrome && <circle cx="32" cy="32" r="32" fill="var(--navy-900)" />}
      <path d="M18 44 V20 L34 44 V20" stroke="#fff" strokeWidth="4.5" strokeLinecap="round" strokeLinejoin="round" fill="none" />
      <circle cx="46" cy="24" r="3.2" fill={dot} />
      <circle cx="46" cy="32" r="3.2" fill={dot} />
      <circle cx="46" cy="40" r="3.2" fill={dot} />
    </svg>
  )
}

export default function Logo({ size = 22, withWordmark = true }) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
      <LogoMark size={size} />
      {withWordmark && (
        <span className="font-brand" style={{ fontWeight: 700, fontSize: size * 0.75, color: 'var(--text)' }}>
          navoro
        </span>
      )}
    </div>
  )
}
