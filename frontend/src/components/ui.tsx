import { createContext, ReactNode, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { X, Loader2, CheckCircle2, AlertTriangle, Info } from 'lucide-react'
import type { Severity } from '../types'

export const cx = (...c: (string | false | null | undefined)[]) => c.filter(Boolean).join(' ')

// ---------------------------------------------------------------- layout
export function PageHeader({ title, subtitle, actions }: { title: string; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="h-page">{title}</h1>
        {subtitle && <p className="mt-1 max-w-3xl text-sm text-slate-500">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function Card({ title, subtitle, actions, children, className, pad = true }: { title?: ReactNode; subtitle?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string; pad?: boolean }) {
  return (
    <section className={cx('card', className)}>
      {(title || actions) && (
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 px-5 py-3.5">
          <div>
            {title && <h2 className="text-sm font-semibold text-ink">{title}</h2>}
            {subtitle && <p className="mt-0.5 text-xs text-slate-500">{subtitle}</p>}
          </div>
          {actions}
        </div>
      )}
      <div className={pad ? 'p-5' : ''}>{children}</div>
    </section>
  )
}

export function Stat({ label, value, hint, tone = 'default', icon }: { label: string; value: ReactNode; hint?: ReactNode; tone?: 'default' | 'good' | 'bad' | 'warn'; icon?: ReactNode }) {
  const color = { default: 'text-ink', good: 'text-emerald-600', bad: 'text-red-600', warn: 'text-amber-600' }[tone]
  return (
    <div className="card p-5">
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</span>
        {icon && <span className="text-slate-400">{icon}</span>}
      </div>
      <div className={cx('mt-2 text-3xl font-semibold tracking-tight', color)}>{value}</div>
      {hint && <div className="mt-1 text-xs text-slate-500">{hint}</div>}
    </div>
  )
}

// ---------------------------------------------------------------- badges
const sevStyle: Record<string, string> = {
  CRITICAL: 'bg-red-600 text-white ring-red-600',
  HIGH: 'bg-orange-50 text-orange-700 ring-orange-200',
  MEDIUM: 'bg-amber-50 text-amber-700 ring-amber-200',
  LOW: 'bg-sky-50 text-sky-700 ring-sky-200',
  NONE: 'bg-slate-50 text-slate-500 ring-slate-200',
}
export function Badge({ children, className }: { children: ReactNode; className?: string }) {
  return <span className={cx('inline-flex items-center gap-1 whitespace-nowrap rounded-md px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide ring-1 ring-inset', className)}>{children}</span>
}
export const SeverityBadge = ({ s }: { s: Severity | string }) => <Badge className={sevStyle[s] || sevStyle.NONE}>{s === 'NONE' ? 'none' : s}</Badge>

export function VerdictBadge({ v }: { v: string }) {
  const st: Record<string, string> = {
    SECURE: 'bg-emerald-50 text-emerald-700 ring-emerald-200', COMPLIANT: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
    INSECURE: 'bg-red-50 text-red-700 ring-red-200', BLOCKED: 'bg-red-50 text-red-700 ring-red-200',
    FLAGGED: 'bg-amber-50 text-amber-800 ring-amber-200',
  }
  return <Badge className={st[v] || sevStyle.NONE}>{v}</Badge>
}
export function StatusBadge({ s }: { s: string }) {
  const st: Record<string, string> = {
    OPEN: 'bg-red-50 text-red-700 ring-red-200', ACKNOWLEDGED: 'bg-amber-50 text-amber-800 ring-amber-200',
    RESOLVED: 'bg-emerald-50 text-emerald-700 ring-emerald-200', SUPPRESSED: 'bg-slate-100 text-slate-600 ring-slate-200',
  }
  return <Badge className={st[s] || sevStyle.NONE}>{s}</Badge>
}
export const TierBadge = ({ tier, label }: { tier: string; label: string }) => {
  const st: Record<string, string> = {
    S1: 'bg-emerald-50 text-emerald-700 ring-emerald-200', S2: 'bg-teal-50 text-teal-700 ring-teal-200', S3: 'bg-amber-50 text-amber-800 ring-amber-200',
    S4: 'bg-orange-50 text-orange-700 ring-orange-200', S5: 'bg-red-50 text-red-700 ring-red-200',
  }
  return <Badge className={st[tier] || sevStyle.NONE}>{tier} · {label}</Badge>
}
export const scoreColor = (s: number) => (s >= 90 ? '#059669' : s >= 75 ? '#0d9488' : s >= 55 ? '#d97706' : s >= 35 ? '#ea580c' : '#dc2626')

// ---------------------------------------------------------------- controls
export function Button({ children, onClick, variant = 'secondary', size = 'md', disabled, busy, type = 'button', title, className }: {
  children: ReactNode; onClick?: () => void; variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'success'; size?: 'sm' | 'md'
  disabled?: boolean; busy?: boolean; type?: 'button' | 'submit'; title?: string; className?: string
}) {
  const v = {
    primary: 'bg-blue-600 text-white hover:bg-blue-700 shadow-sm',
    secondary: 'bg-white text-ink ring-1 ring-inset ring-slate-300 hover:bg-slate-50',
    ghost: 'text-slate-600 hover:bg-slate-100',
    danger: 'bg-white text-red-600 ring-1 ring-inset ring-red-200 hover:bg-red-50',
    success: 'bg-emerald-600 text-white hover:bg-emerald-700 shadow-sm',
  }[variant]
  const s = size === 'sm' ? 'px-2.5 py-1.5 text-xs' : 'px-3.5 py-2 text-sm'
  return (
    <button type={type} title={title} onClick={onClick} disabled={disabled || busy}
      className={cx('inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition disabled:cursor-not-allowed disabled:opacity-50', v, s, className)}>
      {busy && <Loader2 className="h-4 w-4 animate-spin" />}{children}
    </button>
  )
}

export function Select({ value, onChange, options, className, disabled }: { value: string; onChange: (v: string) => void; options: (string | [string, string])[]; className?: string; disabled?: boolean }) {
  return (
    <select value={value} disabled={disabled} onChange={e => onChange(e.target.value)} className={cx('input w-auto py-1.5 pr-8', className)}>
      {options.map(o => (Array.isArray(o) ? <option key={o[0]} value={o[0]}>{o[1]}</option> : <option key={o} value={o}>{o}</option>))}
    </select>
  )
}

export function Segmented<T extends string>({ value, onChange, options }: { value: T; onChange: (v: T) => void; options: [T, string][] }) {
  return (
    <div className="inline-flex rounded-lg bg-slate-100 p-0.5">
      {options.map(([v, l]) => (
        <button key={v} onClick={() => onChange(v)}
          className={cx('rounded-md px-3 py-1.5 text-xs font-medium transition', value === v ? 'bg-white text-ink shadow-sm' : 'text-slate-500 hover:text-ink')}>{l}</button>
      ))}
    </div>
  )
}

export function Tabs({ tabs, value, onChange }: { tabs: [string, string][]; value: string; onChange: (v: string) => void }) {
  return (
    <div className="mb-6 flex gap-1 overflow-x-auto border-b border-slate-200">
      {tabs.map(([k, l]) => (
        <button key={k} onClick={() => onChange(k)}
          className={cx('-mb-px whitespace-nowrap border-b-2 px-4 py-2.5 text-sm font-medium transition', value === k ? 'border-blue-600 text-blue-700' : 'border-transparent text-slate-500 hover:text-ink')}>{l}</button>
      ))}
    </div>
  )
}

export const Spinner = ({ label }: { label?: string }) => (
  <div className="flex items-center justify-center gap-2 py-16 text-sm text-slate-500"><Loader2 className="h-5 w-5 animate-spin" />{label || 'Loading…'}</div>
)
export const Empty = ({ title, hint }: { title: string; hint?: ReactNode }) => (
  <div className="py-12 text-center"><div className="text-sm font-medium text-slate-600">{title}</div>{hint && <div className="mt-1 text-xs text-slate-500">{hint}</div>}</div>
)
export function ErrorBox({ error }: { error: unknown }) {
  if (!error) return null
  return <div className="mb-4 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">{String((error as Error).message || error)}</div>
}

export function KV({ rows }: { rows: [ReactNode, ReactNode][] }) {
  return (
    <dl className="divide-y divide-slate-100 text-sm">
      {rows.map(([k, v], i) => (
        <div key={i} className="grid grid-cols-3 gap-3 py-2"><dt className="text-slate-500">{k}</dt><dd className="col-span-2 break-words text-ink">{v}</dd></div>
      ))}
    </dl>
  )
}

// ---------------------------------------------------------------- overlays
export function Drawer({ open, onClose, title, subtitle, children, width = 'max-w-2xl' }: { open: boolean; onClose: () => void; title: ReactNode; subtitle?: ReactNode; children: ReactNode; width?: string }) {
  useEffect(() => {
    const k = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', k)
    return () => window.removeEventListener('keydown', k)
  }, [onClose])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-slate-900/20 backdrop-blur-[1px]" onClick={onClose} />
      <aside className={cx('relative flex h-full w-full flex-col bg-white shadow-2xl', width)} role="dialog" aria-modal="true">
        <div className="flex items-start justify-between gap-4 border-b border-slate-200 px-6 py-4">
          <div className="min-w-0"><div className="text-base font-semibold text-ink">{title}</div>{subtitle && <div className="mt-0.5 text-xs text-slate-500">{subtitle}</div>}</div>
          <button onClick={onClose} className="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-ink" aria-label="Close"><X className="h-5 w-5" /></button>
        </div>
        <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
      </aside>
    </div>
  )
}

export function Modal({ open, onClose, title, children, footer }: { open: boolean; onClose: () => void; title: string; children: ReactNode; footer?: ReactNode }) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-slate-900/30" onClick={onClose} />
      <div className="relative w-full max-w-lg rounded-xl bg-white shadow-2xl" role="dialog" aria-modal="true">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
          <h3 className="text-base font-semibold">{title}</h3>
          <button onClick={onClose} className="rounded-md p-1 text-slate-400 hover:bg-slate-100" aria-label="Close"><X className="h-5 w-5" /></button>
        </div>
        <div className="max-h-[70vh] overflow-y-auto px-5 py-4">{children}</div>
        {footer && <div className="flex justify-end gap-2 border-t border-slate-200 px-5 py-3">{footer}</div>}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------- toasts
type Toast = { id: number; kind: 'ok' | 'err' | 'info'; text: string }
const ToastCtx = createContext<(kind: Toast['kind'], text: string) => void>(() => {})
export const useToast = () => useContext(ToastCtx)
export function ToastProvider({ children }: { children: ReactNode }) {
  const [list, setList] = useState<Toast[]>([])
  const id = useRef(0)
  const push = useCallback((kind: Toast['kind'], text: string) => {
    const t = { id: ++id.current, kind, text }
    setList(l => [...l, t])
    setTimeout(() => setList(l => l.filter(x => x.id !== t.id)), kind === 'err' ? 7000 : 4000)
  }, [])
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="fixed bottom-4 right-4 z-[60] flex w-96 max-w-[calc(100vw-2rem)] flex-col gap-2">
        {list.map(t => (
          <div key={t.id} className={cx('flex items-start gap-2 rounded-lg border bg-white px-4 py-3 text-sm shadow-lg',
            t.kind === 'err' ? 'border-red-200' : t.kind === 'ok' ? 'border-emerald-200' : 'border-slate-200')}>
            {t.kind === 'err' ? <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-red-600" /> : t.kind === 'ok' ? <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" /> : <Info className="mt-0.5 h-4 w-4 shrink-0 text-blue-600" />}
            <span className="text-ink">{t.text}</span>
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  )
}

// ---------------------------------------------------------------- data hook
export function useLoad<T>(fn: () => Promise<T>, deps: unknown[]) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    let live = true
    setLoading(true)
    fn().then(d => { if (live) { setData(d); setError(null) } }).catch(e => live && setError(e)).finally(() => live && setLoading(false))
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])
  return { data, error, loading, reload: () => setTick(t => t + 1), setData }
}

// ListInput edits a list of short strings as removable chips.
export function ListInput({ value, onChange, placeholder, disabled, options }: { value: string[]; onChange: (v: string[]) => void; placeholder?: string; disabled?: boolean; options?: string[] }) {
  const [t, setT] = useState('')
  const add = (v: string) => { v = v.trim(); if (v && !value.includes(v)) onChange([...value, v]); setT('') }
  return (
    <div className="rounded-lg border border-slate-300 bg-white p-1.5">
      <div className="flex flex-wrap gap-1.5">
        {value.map(v => <span key={v} className="inline-flex items-center gap-1 rounded-md bg-slate-100 px-2 py-0.5 text-xs">{v}{!disabled && <button onClick={() => onChange(value.filter(x => x !== v))} aria-label={'remove ' + v}><X className="h-3 w-3 text-slate-400 hover:text-red-600" /></button>}</span>)}
        {!disabled && (options ? (
          <select className="rounded-md border-0 bg-transparent py-0.5 text-xs text-slate-500 focus:ring-0" value="" onChange={e => add(e.target.value)}>
            <option value="">+ add…</option>{options.filter(o => !value.includes(o)).map(o => <option key={o} value={o}>{o}</option>)}
          </select>
        ) : <input className="min-w-[120px] flex-1 border-0 px-1 py-0.5 text-xs focus:outline-none" placeholder={placeholder} value={t} onChange={e => setT(e.target.value)}
          onKeyDown={e => { if (e.key === 'Enter' || e.key === ',') { e.preventDefault(); add(t) } }} onBlur={() => t && add(t)} />)}
      </div>
    </div>
  )
}

