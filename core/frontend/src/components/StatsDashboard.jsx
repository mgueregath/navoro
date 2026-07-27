import { useEffect, useRef, useState } from 'react'
import { Line, LineChart, ResponsiveContainer, Tooltip, YAxis } from 'recharts'
import { api } from '../api'
import { useTranslation } from '../i18n'

const POLL_MS = 4000
const HISTORY_LEN = 30

// Each StatMetric the backend reports is a single point-in-time reading —
// engines only ever expose "the value right now" (pg_stat_database, SHOW
// GLOBAL STATUS, INFO, ...), not a stored time series. Charting a trend is
// entirely client-side: poll Stats() repeatedly and keep a rolling buffer
// per metric Label in state. One tile = one series, so no categorical
// palette/legend is needed (dataviz skill: a single series needs no legend
// box) — every sparkline just uses the app's own --accent token.
export default function StatsDashboard({ connId, onClose }) {
  const { t } = useTranslation()
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(true)
  const historyRef = useRef({}) // label -> [{t, value, unit}]
  const [, forceRender] = useState(0)

  useEffect(() => {
    let cancelled = false
    const poll = () => {
      api
        .stats(connId)
        .then((res) => {
          if (cancelled) return
          const now = Date.now()
          for (const m of res.metrics || []) {
            const hist = historyRef.current[m.label] || []
            hist.push({ t: now, value: m.value, unit: m.unit })
            historyRef.current[m.label] = hist.slice(-HISTORY_LEN)
          }
          setLoading(false)
          forceRender((n) => n + 1)
        })
        .catch((e) => {
          if (!cancelled) {
            setError(String(e.message || e))
            setLoading(false)
          }
        })
    }
    poll()
    const iv = setInterval(poll, POLL_MS)
    return () => {
      cancelled = true
      clearInterval(iv)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connId])

  const labels = Object.keys(historyRef.current)

  return (
    <div className="overlay">
      <div className="overlay-card" style={{ width: 820, maxWidth: '94vw' }}>
        <h2 className="font-brand">{t('statsDashboard.title')}</h2>
        <p>{t('statsDashboard.subtitle')}</p>

        {error && <div className="error-text">{error}</div>}
        {loading && !error && <div className="empty-hint small">{t('statsDashboard.loading')}</div>}
        {!loading && labels.length === 0 && !error && <div className="empty-hint small">{t('statsDashboard.noMetrics')}</div>}

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: 12, maxHeight: '64vh', overflowY: 'auto' }}>
          {labels.map((label) => {
            const hist = historyRef.current[label]
            const latest = hist[hist.length - 1]
            return (
              <div key={label} style={{ border: '1px solid var(--border)', borderRadius: 8, padding: 10 }}>
                <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{label}</div>
                <div style={{ fontSize: 20, fontWeight: 600, fontVariantNumeric: 'tabular-nums' }}>
                  {formatValue(latest?.value)}
                  <span style={{ fontSize: 11, color: 'var(--text-muted)', fontWeight: 400, marginLeft: 4 }}>{latest?.unit}</span>
                </div>
                {hist.length > 1 && (
                  <div style={{ height: 40, marginTop: 4 }}>
                    <ResponsiveContainer width="100%" height="100%">
                      <LineChart data={hist}>
                        <YAxis hide domain={['dataMin', 'dataMax']} />
                        <Tooltip
                          formatter={(v) => [formatValue(v), label]}
                          labelFormatter={(t) => new Date(t).toLocaleTimeString()}
                          contentStyle={{ fontSize: 11, background: 'var(--surface)', border: '1px solid var(--border)' }}
                        />
                        <Line type="monotone" dataKey="value" stroke="var(--accent)" strokeWidth={2} dot={false} isAnimationActive={false} />
                      </LineChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </div>
            )
          })}
        </div>

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button className="btn" style={{ flex: 1 }} onClick={onClose}>
            {t('common.close')}
          </button>
        </div>
      </div>
    </div>
  )
}

function formatValue(v) {
  if (v == null) return ''
  if (Number.isInteger(v)) return v.toLocaleString()
  return v.toFixed(2)
}
