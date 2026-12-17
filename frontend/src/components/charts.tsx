import { useState } from 'react'
import { cx, scoreColor } from './ui'
import type { QuotaStatus } from '../types'
import { fmtDay, fmtNum } from '../api'

// ---------------------------------------------------------------- score gauge
export function ScoreGauge({ score, size = 200, label }: { score: number; size?: number; label?: string }) {
  const r = 80, cx0 = 100, cy0 = 100, len = Math.PI * r
  const v = Math.max(0, Math.min(100, score))
  const c = scoreColor(v)
  return (
    <svg viewBox="0 0 200 120" width={size} height={size * 0.6} role="img" aria-label={`Degree of Sovereignty ${v}`}>
      <path d={`M ${cx0 - r} ${cy0} A ${r} ${r} 0 0 1 ${cx0 + r} ${cy0}`} fill="none" stroke="#e2e8f0" strokeWidth="14" strokeLinecap="round" />
      <path d={`M ${cx0 - r} ${cy0} A ${r} ${r} 0 0 1 ${cx0 + r} ${cy0}`} fill="none" stroke={c} strokeWidth="14" strokeLinecap="round"
        strokeDasharray={`${(len * v) / 100} ${len}`} />
      {[35, 55, 75, 90].map(t => {
        const a = Math.PI * (1 - t / 100)
        return <line key={t} x1={cx0 + (r - 11) * Math.cos(a)} y1={cy0 - (r - 11) * Math.sin(a)} x2={cx0 + (r + 11) * Math.cos(a)} y2={cy0 - (r + 11) * Math.sin(a)} stroke="#fff" strokeWidth="2" />
      })}
      <text x="100" y="92" textAnchor="middle" fontSize="38" fontWeight="700" fill="#0f172a">{v.toFixed(1)}</text>
      <text x="100" y="112" textAnchor="middle" fontSize="10" fill="#64748b">{label || 'out of 100'}</text>
    </svg>
  )
}

// ---------------------------------------------------------------- stacked bars
export type Series = { key: string; label: string; color: string }
export function StackedBars({ data, series, height = 180, xKey = 'day' }: { data: Record<string, any>[]; series: Series[]; height?: number; xKey?: string }) {
  const [hover, setHover] = useState<number | null>(null)
  const max = Math.max(1, ...data.map(d => series.reduce((s, x) => s + (Number(d[x.key]) || 0), 0)))
  const w = 100 / Math.max(1, data.length)
  return (
    <div>
      <div className="relative" style={{ height }}>
        <div className="absolute inset-0 flex items-end gap-[2px]">
          {data.map((d, i) => {
            const tot = series.reduce((s, x) => s + (Number(d[x.key]) || 0), 0)
            return (
              <div key={i} className="relative flex h-full flex-col justify-end" style={{ width: `${w}%` }} onMouseEnter={() => setHover(i)} onMouseLeave={() => setHover(null)}>
                <div className={cx('flex w-full flex-col-reverse overflow-hidden rounded-t-sm', hover === i && 'opacity-80')} style={{ height: `${(tot / max) * 100}%` }}>
                  {series.map(s => {
                    const v = Number(d[s.key]) || 0
                    return v > 0 ? <div key={s.key} style={{ height: `${(v / tot) * 100}%`, background: s.color }} /> : null
                  })}
                </div>
                {hover === i && (
                  <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 whitespace-nowrap rounded-md bg-slate-900 px-2.5 py-1.5 text-[11px] text-white shadow-lg">
                    <div className="font-semibold">{fmtDay(String(d[xKey]))}</div>
                    {series.map(s => <div key={s.key}><span className="mr-1 inline-block h-2 w-2 rounded-sm" style={{ background: s.color }} />{s.label}: {fmtNum(Number(d[s.key]) || 0)}</div>)}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </div>
      <div className="mt-1.5 flex justify-between text-[10px] text-slate-400">
        <span>{data[0] && fmtDay(String(data[0][xKey]))}</span><span>{data.length > 2 && fmtDay(String(data[Math.floor(data.length / 2)][xKey]))}</span><span>{data.length > 1 && fmtDay(String(data[data.length - 1][xKey]))}</span>
      </div>
      <Legend series={series} />
    </div>
  )
}

export function Legend({ series }: { series: { label: string; color: string }[] }) {
  return (
    <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-500">
      {series.map(s => <span key={s.label} className="inline-flex items-center gap-1.5"><span className="h-2.5 w-2.5 rounded-sm" style={{ background: s.color }} />{s.label}</span>)}
    </div>
  )
}

// ---------------------------------------------------------------- line chart
export function LineChart({ points, height = 160, bands = true }: { points: { x: string; y: number }[]; height?: number; bands?: boolean }) {
  const [hover, setHover] = useState<number | null>(null)
  if (points.length === 0) return <div className="py-8 text-center text-xs text-slate-400">No data yet</div>
  const lo = Math.min(...points.map(p => p.y)), hi = Math.max(...points.map(p => p.y))
  const min = Math.max(0, Math.floor((lo - 6) / 5) * 5), max = Math.min(100, Math.ceil((hi + 6) / 5) * 5)
  const W = 600, H = 160, pad = 6
  const xs = (i: number) => pad + (i * (W - 2 * pad)) / Math.max(1, points.length - 1)
  const ys = (v: number) => H - pad - ((v - min) / (max - min)) * (H - 2 * pad)
  const d = points.map((p, i) => `${i ? 'L' : 'M'}${xs(i).toFixed(1)},${ys(p.y).toFixed(1)}`).join(' ')
  const area = d + ` L${xs(points.length - 1)},${H - pad} L${xs(0)},${H - pad} Z`
  return (
    <div className="relative">
      <svg viewBox={`0 0 ${W} ${H}`} width="100%" height={height} preserveAspectRatio="none"
        onMouseLeave={() => setHover(null)}
        onMouseMove={e => {
          const b = (e.currentTarget as SVGSVGElement).getBoundingClientRect()
          const i = Math.round(((e.clientX - b.left) / b.width) * (points.length - 1))
          setHover(Math.max(0, Math.min(points.length - 1, i)))
        }}>
        {bands && [90, 75, 55, 35].filter(t => t > min && t < max).map(t => <line key={t} x1={0} x2={W} y1={ys(t)} y2={ys(t)} stroke="#e2e8f0" strokeDasharray="4 4" vectorEffect="non-scaling-stroke" />)}
        <path d={area} fill="url(#lg)" opacity={0.35} />
        <defs><linearGradient id="lg" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stopColor="#2563eb" /><stop offset="1" stopColor="#2563eb" stopOpacity="0" /></linearGradient></defs>
        <path d={d} fill="none" stroke="#2563eb" strokeWidth="2" vectorEffect="non-scaling-stroke" />
        {hover !== null && <line x1={xs(hover)} x2={xs(hover)} y1={0} y2={H} stroke="#94a3b8" vectorEffect="non-scaling-stroke" />}
      </svg>
      {hover !== null && (
        <div className="pointer-events-none absolute top-0 rounded-md bg-slate-900 px-2 py-1 text-[11px] text-white" style={{ left: `calc(${(xs(hover) / W) * 100}% + 6px)` }}>
          {fmtDay(points[hover].x.slice(0, 10))}: <b>{points[hover].y.toFixed(1)}</b>
        </div>
      )}
      <div className="mt-1 flex justify-between text-[10px] text-slate-400"><span>{fmtDay(points[0].x.slice(0, 10))}</span><span>axis {min}–{max}{bands ? ' · dashed lines = tier boundaries' : ''}</span><span>{fmtDay(points[points.length - 1].x.slice(0, 10))}</span></div>
    </div>
  )
}

// ---------------------------------------------------------------- donut
export function Donut({ items, size = 140 }: { items: { label: string; value: number; color: string }[]; size?: number }) {
  const total = items.reduce((s, x) => s + x.value, 0)
  let acc = 0
  const r = 52, c = 2 * Math.PI * r
  return (
    <div className="flex items-center gap-5">
      <svg width={size} height={size} viewBox="0 0 140 140" className="shrink-0">
        <circle cx="70" cy="70" r={r} fill="none" stroke="#f1f5f9" strokeWidth="18" />
        {total > 0 && items.map(it => {
          const len = (it.value / total) * c
          const el = <circle key={it.label} cx="70" cy="70" r={r} fill="none" stroke={it.color} strokeWidth="18" strokeDasharray={`${len} ${c - len}`} strokeDashoffset={-acc} transform="rotate(-90 70 70)" />
          acc += len
          return el
        })}
        <text x="70" y="68" textAnchor="middle" fontSize="22" fontWeight="700" fill="#0f172a">{fmtNum(total)}</text>
        <text x="70" y="86" textAnchor="middle" fontSize="10" fill="#64748b">total</text>
      </svg>
      <div className="min-w-0 flex-1 space-y-1.5 text-xs">
        {items.filter(i => i.value > 0).map(i => (
          <div key={i.label} className="flex items-center justify-between gap-2">
            <span className="flex min-w-0 items-center gap-1.5 text-slate-600"><span className="h-2.5 w-2.5 shrink-0 rounded-sm" style={{ background: i.color }} /><span className="truncate">{i.label}</span></span>
            <span className="font-semibold text-ink">{fmtNum(i.value)}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------- usage bar
export function UsageBar({ q, compact }: { q: QuotaStatus; compact?: boolean }) {
  const color = { ok: 'bg-blue-600', warn: 'bg-amber-500', critical: 'bg-orange-600', exhausted: 'bg-red-600' }[q.level]
  const p = q.limit > 0 ? Math.min(100, q.percent) : 0
  return (
    <div>
      <div className="mb-1 flex items-baseline justify-between gap-2 text-xs">
        <span className="truncate text-slate-600">{q.label}</span>
        <span className={cx('whitespace-nowrap font-medium', q.level === 'ok' ? 'text-slate-700' : q.level === 'warn' ? 'text-amber-700' : 'text-red-700')}>
          {q.limit > 0 ? `${fmtNum(q.used)} / ${fmtNum(q.limit)}` : 'unlimited'}{!compact && q.limit > 0 && <span className="ml-1 text-slate-400">({q.percent}%)</span>}
        </span>
      </div>
      <div className="relative h-2 overflow-hidden rounded-full bg-slate-100">
        <div className={cx('h-full rounded-full transition-all', color)} style={{ width: `${p}%` }} />
        {!compact && <><span className="absolute top-0 h-full w-px bg-white" style={{ left: '80%' }} /><span className="absolute top-0 h-full w-px bg-white" style={{ left: '95%' }} /></>}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------- horizontal bars
export function HBar({ value, max, color = '#2563eb' }: { value: number; max: number; color?: string }) {
  return <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-100"><div className="h-full rounded-full" style={{ width: `${max ? Math.min(100, (value / max) * 100) : 0}%`, background: color }} /></div>
}

export const SEV_COLORS: Record<string, string> = { CRITICAL: '#dc2626', HIGH: '#f97316', MEDIUM: '#f59e0b', LOW: '#38bdf8' }
export const CAT_COLORS = ['#2563eb', '#7c3aed', '#db2777', '#f97316', '#0d9488', '#65a30d', '#0891b2', '#a16207', '#475569', '#e11d48', '#4f46e5', '#059669']
