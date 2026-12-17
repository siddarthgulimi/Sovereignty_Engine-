import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Download, Search, CircleDot, CheckCircle2, RotateCcw, EyeOff, MessageSquare, Eye, Repeat } from 'lucide-react'
import { api, ago, fmtBytes, fmtDate, fmtNum, qs } from '../api'
import type { Analytics, Flag, RuleDoc, TxResult, App } from '../types'
import { Button, Card, cx, Drawer, Empty, ErrorBox, KV, PageHeader, Segmented, Select, SeverityBadge, Spinner, StatusBadge, useLoad, useToast } from '../components/ui'
import { CAT_COLORS, Donut, HBar, LineChart, SEV_COLORS, StackedBars } from '../components/charts'
import { TxDrawer } from './Transmissions'

const CATEGORIES = ['ATAG', 'JURISDICTION', 'UNAPPROVED_CLOUD', 'THIRD_PARTY', 'TRANSIT_ENCRYPTION', 'TAGGING', 'ROUTING', 'VOLUME', 'RESIDENCY', 'KEY_CUSTODY', 'PUBLIC_ACCESS', 'IAM', 'TRANSIT', 'LOGGING', 'QUOTA']
const nice = (s: string) => s === 'ATAG' ? 'ATAG' : s.replace(/_/g, ' ').toLowerCase().replace(/^./, c => c.toUpperCase())
const iso = (d: Date) => d.toISOString().slice(0, 10)

export default function Flags() {
  const [params, setParams] = useSearchParams()
  const [range, setRange] = useState<'7' | '30' | '60' | 'custom'>('30')
  const [from, setFrom] = useState(iso(new Date(Date.now() - 30 * 864e5)))
  const [to, setTo] = useState(iso(new Date()))
  const [severity, setSeverity] = useState('')
  const [category, setCategory] = useState(params.get('category') || '')
  const [status, setStatus] = useState('')
  const [subject, setSubject] = useState('')
  const [q, setQ] = useState('')
  const open = params.get('open')
  useEffect(() => {
    if (range !== 'custom') { setFrom(iso(new Date(Date.now() - Number(range) * 864e5))); setTo(iso(new Date())) }
  }, [range])

  const an = useLoad(() => api.get<Analytics>('/flags/analytics' + qs({ from, to })), [from, to])
  const list = useLoad(() => api.get<Flag[]>('/flags' + qs({ from, to, severity, category, status, subject, q })), [from, to, severity, category, status, subject, q])
  const app = useLoad(() => api.get<{ can: Record<string, boolean> }>('/app'), [])
  const a = an.data

  const sevSeries = ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW'].map(s => ({ key: s, label: s.toLowerCase(), color: SEV_COLORS[s] }))
  const dayData = useMemo(() => (a?.days || []).map(d => ({ day: d.day, ...d.opened, resolved: d.resolved })), [a])
  const mttr = a ? Object.entries(a.mttr_hours).sort((x, y) => ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW'].indexOf(x[0]) - ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW'].indexOf(y[0])) : []

  return (
    <div>
      <PageHeader title="Flag history & deep analysis"
        subtitle="Every flag the embedded engine has raised for this app: what fired, where, why, when, how often it recurred, how it was resolved, and how the Degree of Sovereignty moved."
        actions={<a href="/api/v1/export?kind=flags"><Button><Download className="h-4 w-4" />Export CSV</Button></a>} />

      <div className="mb-6 flex flex-wrap items-center gap-3">
        <Segmented value={range} onChange={setRange} options={[['7', '7 days'], ['30', '30 days'], ['60', '60 days'], ['custom', 'Custom']]} />
        {range === 'custom' && <><input type="date" className="input w-auto py-1.5" value={from} onChange={e => setFrom(e.target.value)} /><span className="text-slate-400">to</span><input type="date" className="input w-auto py-1.5" value={to} onChange={e => setTo(e.target.value)} /></>}
      </div>
      <ErrorBox error={an.error} />
      {!a ? <Spinner /> : (
        <>
          <div className="mb-6 grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-6">
            {[['Flags in range', fmtNum(a.total)], ['Active', fmtNum(a.active)], ['Resolved', fmtNum(a.resolved)], ['Regressions (reopened)', fmtNum(a.reopened)], ['Total occurrences', fmtNum(a.occurrences)],
              ['Score change', a.score_start !== undefined && a.score_end !== undefined ? `${a.score_start.toFixed(1)} → ${a.score_end.toFixed(1)}` : '—']].map(([l, v]) => (
              <div key={l} className="card p-4"><div className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">{l}</div><div className="mt-1.5 text-xl font-semibold">{v}</div></div>
            ))}
          </div>
          <div className="mb-6 grid gap-5 xl:grid-cols-3">
            <Card title="New and recurring flags per day" subtitle="Opened or reopened flags by severity" className="xl:col-span-2"><StackedBars data={dayData} series={sevSeries} height={180} /></Card>
            <Card title="By category"><Donut items={Object.entries(a.by_category).sort((x, y) => y[1] - x[1]).map(([k, v], i) => ({ label: nice(k), value: v, color: CAT_COLORS[i % CAT_COLORS.length] }))} /></Card>
            <Card title="Degree of Sovereignty over the window" className="xl:col-span-2"><LineChart points={a.days.filter(d => d.score !== undefined).map(d => ({ x: d.day, y: d.score! }))} height={150} /></Card>
            <Card title="Mean time to resolve">
              {mttr.length === 0 ? <Empty title="No resolved flags in range" /> : (
                <div className="space-y-3">{mttr.map(([s, h]) => (
                  <div key={s}><div className="mb-1 flex justify-between text-xs"><SeverityBadge s={s} /><span className="font-semibold">{h < 48 ? `${h.toFixed(1)} h` : `${(h / 24).toFixed(1)} days`}</span></div><HBar value={h} max={Math.max(...mttr.map(x => x[1]))} color={SEV_COLORS[s]} /></div>
                ))}</div>
              )}
              <div className="mt-4 grid grid-cols-2 gap-2 text-xs">{Object.entries(a.by_status).map(([k, v]) => <div key={k} className="flex items-center justify-between rounded-md bg-slate-50 px-2.5 py-1.5"><StatusBadge s={k} /><b>{v}</b></div>)}</div>
            </Card>
          </div>
          <div className="mb-6 grid gap-5 xl:grid-cols-2">
            <Card title="Recurring rules" subtitle="Which rules fire most, and what resolving them did to the score" pad={false}>
              <div className="overflow-x-auto">
                <table className="tbl"><thead><tr><th>Rule</th><th className="text-right">Flags</th><th className="text-right">Occurrences</th><th className="text-right">Open</th><th className="text-right">Reopened</th><th className="text-right">Avg score gain</th></tr></thead>
                  <tbody>{a.top_rules.slice(0, 10).map(r => (
                    <tr key={r.rule_id} className="cursor-pointer" onClick={() => setQ(r.rule_id)}>
                      <td><div className="flex items-center gap-2"><SeverityBadge s={r.severity} /><span className="mono text-xs">{r.rule_id}</span></div><div className="mt-0.5 text-xs text-slate-500">{r.title}</div></td>
                      <td className="text-right">{r.flags}</td><td className="text-right font-semibold">{fmtNum(r.occurrences)}</td><td className="text-right">{r.open || '—'}</td><td className="text-right">{r.reopened || '—'}</td>
                      <td className={cx('text-right', r.avg_score_gain > 0 ? 'text-emerald-700' : r.avg_score_gain < 0 ? 'text-red-700' : 'text-slate-400')}>{r.avg_score_gain ? (r.avg_score_gain > 0 ? '+' : '') + r.avg_score_gain.toFixed(1) : '—'}</td>
                    </tr>))}</tbody></table>
              </div>
            </Card>
            <Card title="Most affected routes and stores" pad={false}>
              <ul className="divide-y divide-slate-100">{a.top_subjects.map(s => (
                <li key={s.subject_id} className="px-5 py-3"><div className="flex items-center justify-between gap-2"><span className="truncate text-sm">{s.label}</span><span className="whitespace-nowrap text-xs text-slate-500">{s.flags} flags · {fmtNum(s.occurrences)}× · {s.open} open</span></div>
                  <div className="mt-1.5"><HBar value={s.occurrences} max={a.top_subjects[0]?.occurrences || 1} color={s.subject_type === 'storage' ? '#7c3aed' : '#2563eb'} /></div>
                  <div className="mt-1 text-[10px] uppercase tracking-wide text-slate-400">{s.subject_type}</div></li>))}</ul>
            </Card>
          </div>
        </>
      )}

      <Card title="All flags" pad={false}>
        <div className="flex flex-wrap items-center gap-3 border-b border-slate-100 px-5 py-3">
          <Select value={status} onChange={setStatus} options={[['', 'Any status'], ['OPEN,ACKNOWLEDGED', 'Active'], 'OPEN', 'ACKNOWLEDGED', 'RESOLVED', 'SUPPRESSED']} />
          <Select value={severity} onChange={setSeverity} options={[['', 'Any severity'], 'CRITICAL', 'HIGH', 'MEDIUM', 'LOW']} />
          <Select value={category} onChange={setCategory} options={[['', 'Any category'], ...CATEGORIES.map(c => [c, nice(c)] as [string, string])]} />
          <Select value={subject} onChange={setSubject} options={[['', 'Transmissions, storage & quota'], ['transmission', 'Transmissions'], ['storage', 'Storage'], ['quota', 'Quota']]} />
          <div className="relative ml-auto min-w-[220px]"><Search className="absolute left-2.5 top-2.5 h-4 w-4 text-slate-400" /><input className="input py-1.5 pl-8" placeholder="Rule id, route, store, cause…" value={q} onChange={e => setQ(e.target.value)} /></div>
        </div>
        <ErrorBox error={list.error} />
        {list.loading && !list.data ? <Spinner /> : !list.data || list.data.length === 0 ? <Empty title="No flags match" /> : (
          <div className="overflow-x-auto">
            <table className="tbl">
              <thead><tr><th>Severity</th><th>Status</th><th>What fired</th><th>Where</th><th>First seen</th><th>Last seen</th><th className="text-right">Times</th><th className="text-right">Score at open → resolve</th></tr></thead>
              <tbody>
                {list.data.map(f => (
                  <tr key={f.flag_id} className="cursor-pointer" onClick={() => setParams({ open: f.flag_id })}>
                    <td><SeverityBadge s={f.severity} /></td>
                    <td><StatusBadge s={f.status} />{f.reopened > 0 && <div className="mt-1 inline-flex items-center gap-1 text-[10px] text-red-600"><Repeat className="h-3 w-3" />reopened {f.reopened}×</div>}</td>
                    <td className="max-w-[320px]"><div className="text-sm font-medium">{f.title}</div><div className="mono text-[11px] text-slate-400">{f.rule_id} · {nice(f.category)}</div></td>
                    <td className="max-w-[280px]"><div className="truncate text-xs">{f.subject_label}</div><div className="truncate text-[11px] text-slate-400">{f.where}</div></td>
                    <td className="whitespace-nowrap text-xs text-slate-500">{fmtDate(f.first_seen)}</td>
                    <td className="whitespace-nowrap text-xs text-slate-500">{ago(f.last_seen)}</td>
                    <td className="text-right font-semibold">{f.occurrences}</td>
                    <td className="whitespace-nowrap text-right text-xs">{f.score_at_open.toFixed(1)}{f.score_at_resolve !== undefined && f.score_at_resolve !== null ? <> → <b className={f.score_at_resolve >= f.score_at_open ? 'text-emerald-700' : 'text-red-700'}>{f.score_at_resolve.toFixed(1)}</b></> : ''}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      {open && <FlagDrawer id={open} canTriage={!!app.data?.can.triage} onClose={() => { params.delete('open'); setParams(params) }} onChange={() => { list.reload(); an.reload() }} />}
    </div>
  )
}

const ACTION_ICON: Record<string, JSX.Element> = {
  OPENED: <CircleDot className="h-3.5 w-3.5 text-red-600" />, REOPENED: <RotateCcw className="h-3.5 w-3.5 text-red-600" />, RECURRED: <Repeat className="h-3.5 w-3.5 text-amber-600" />,
  ACKNOWLEDGED: <Eye className="h-3.5 w-3.5 text-amber-600" />, RESOLVED: <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" />, AUTO_RESOLVED: <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" />,
  SUPPRESSED: <EyeOff className="h-3.5 w-3.5 text-slate-500" />, NOTE: <MessageSquare className="h-3.5 w-3.5 text-blue-600" />, OPEN: <CircleDot className="h-3.5 w-3.5 text-red-600" />,
}

function FlagDrawer({ id, onClose, onChange, canTriage }: { id: string; onClose: () => void; onChange: () => void; canTriage: boolean }) {
  const toast = useToast()
  const { data, error, reload } = useLoad(() => api.get<{ flag: Flag; related: TxResult[]; rule?: RuleDoc }>('/flags/' + id), [id])
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState('')
  const [tx, setTx] = useState<string | null>(null)
  const set = async (status: string) => {
    setBusy(status)
    try { await api.post(`/flags/${id}/status`, { status, note }); toast('ok', status === 'NOTE' ? 'Note added' : `Flag ${status.toLowerCase()}`); setNote(''); reload(); onChange() }
    catch (e) { toast('err', String((e as Error).message)) } finally { setBusy('') }
  }
  const f = data?.flag
  return (
    <Drawer open onClose={onClose} width="max-w-3xl" title={f?.title || id} subtitle={f && <span className="mono">{f.flag_id} · {f.rule_id}</span>}>
      <ErrorBox error={error} />
      {!f ? <Spinner /> : (
        <div className="space-y-6">
          <div className="flex flex-wrap items-center gap-2"><SeverityBadge s={f.severity} /><StatusBadge s={f.status} /><span className="text-xs text-slate-500">{nice(f.category)} · {f.subject_type}</span>{f.reopened > 0 && <span className="text-xs font-medium text-red-600">regressed {f.reopened}×</span>}</div>
          <section className="grid gap-4 sm:grid-cols-2">
            <div className="rounded-lg border border-slate-200 p-4"><div className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">What</div><div className="mt-1 text-sm font-medium">{f.title}</div>
              {data!.rule && <div className="mt-2 text-xs text-slate-500">Rule <span className="mono">{data!.rule.rule_id}</span> fires when <i>{data!.rule.condition}</i>. Severity: {data!.rule.severity}.</div>}</div>
            <div className="rounded-lg border border-slate-200 p-4"><div className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Where</div><div className="mt-1 text-sm">{f.subject_label}</div><div className="mt-1 text-xs text-slate-500">{f.where}</div></div>
            <div className="rounded-lg border border-red-100 bg-red-50/40 p-4 sm:col-span-2"><div className="text-[11px] font-semibold uppercase tracking-wide text-red-400">Why it fired (root cause)</div><div className="mt-1 text-sm text-ink">{f.root_cause}</div>
              {Object.keys(f.evidence || {}).length > 0 && <div className="mt-2 flex flex-wrap gap-1.5">{Object.entries(f.evidence).filter(([, v]) => v).map(([k, v]) => <span key={k} className="mono rounded bg-white px-1.5 py-0.5 text-[10px] text-slate-600 ring-1 ring-slate-200">{k}={v}</span>)}</div>}
              {f.remediation && <div className="mt-2 text-xs text-slate-600"><b>Remediation:</b> {f.remediation}</div>}</div>
          </section>
          <section><h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">When</h3>
            <KV rows={[['First seen', fmtDate(f.first_seen)], ['Last seen', `${fmtDate(f.last_seen)} (${ago(f.last_seen)})`], ['Occurrences', fmtNum(f.occurrences)],
              ...(f.bytes_involved ? [['Data involved', fmtBytes(f.bytes_involved)] as [string, string]] : []),
              ['Score when opened', f.score_at_open.toFixed(1)],
              ...(f.resolved_at ? [['Resolved', `${fmtDate(f.resolved_at)} by ${f.resolved_by}: ${f.resolution_note}`] as [string, string], ['Score when resolved', f.score_at_resolve !== undefined ? `${f.score_at_resolve!.toFixed(1)} (${(f.score_at_resolve! - f.score_at_open >= 0 ? '+' : '') + (f.score_at_resolve! - f.score_at_open).toFixed(1)})` : '—'] as [string, string]] : [])]} />
          </section>
          <section><h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">How it evolved</h3>
            <ol className="relative ml-2 border-l border-slate-200">
              {(f.timeline || []).map((t, i) => (
                <li key={i} className="mb-3 ml-4">
                  <span className="absolute -left-[9px] flex h-4 w-4 items-center justify-center rounded-full bg-white">{ACTION_ICON[t.action] || <CircleDot className="h-3.5 w-3.5 text-slate-400" />}</span>
                  <div className="flex flex-wrap items-baseline gap-x-2 text-xs"><b className="text-ink">{t.action.replace('_', ' ')}</b><span className="text-slate-500">{fmtDate(t.at)} · {t.actor}</span>{t.score ? <span className="text-slate-400">score {t.score.toFixed(1)}</span> : null}</div>
                  {t.note && <div className="mt-0.5 text-xs text-slate-600">{t.note}</div>}
                </li>
              ))}
            </ol>
          </section>
          {canTriage && (
            <section className="rounded-lg border border-slate-200 p-4">
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Triage</h3>
              <textarea className="input mb-3" rows={2} placeholder="Note (what was done, ticket id, justification)…" value={note} onChange={e => setNote(e.target.value)} />
              <div className="flex flex-wrap gap-2">
                {f.status !== 'ACKNOWLEDGED' && f.status !== 'RESOLVED' && <Button size="sm" busy={busy === 'ACKNOWLEDGED'} onClick={() => set('ACKNOWLEDGED')}><Eye className="h-3.5 w-3.5" />Acknowledge</Button>}
                {f.status !== 'RESOLVED' && <Button size="sm" variant="success" busy={busy === 'RESOLVED'} onClick={() => set('RESOLVED')}><CheckCircle2 className="h-3.5 w-3.5" />Resolve</Button>}
                {f.status !== 'SUPPRESSED' && <Button size="sm" busy={busy === 'SUPPRESSED'} onClick={() => set('SUPPRESSED')}><EyeOff className="h-3.5 w-3.5" />Suppress</Button>}
                {(f.status === 'RESOLVED' || f.status === 'SUPPRESSED') && <Button size="sm" busy={busy === 'OPEN'} onClick={() => set('OPEN')}><RotateCcw className="h-3.5 w-3.5" />Reopen</Button>}
                <Button size="sm" variant="ghost" disabled={!note} busy={busy === 'NOTE'} onClick={() => set('NOTE')}><MessageSquare className="h-3.5 w-3.5" />Add note</Button>
              </div>
              <p className="mt-2 text-[11px] text-slate-400">Storage flags also resolve automatically when a rescan passes. A resolved flag that fires again is reopened as a regression.</p>
            </section>
          )}
          {data!.related.length > 0 && (
            <section><h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Transfers that triggered this flag (latest {data!.related.length})</h3>
              <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                {data!.related.map(t => (
                  <li key={t.event.event_id}><button onClick={() => setTx(t.event.event_id)} className="flex w-full items-center gap-3 px-3 py-2 text-left text-xs hover:bg-slate-50">
                    <span className="mono text-slate-500">{t.event.event_id}</span><span className="text-slate-500">{fmtDate(t.event.timestamp)}</span><span className="ml-auto">{fmtBytes(t.event.bytes)}</span></button></li>
                ))}
              </ul>
            </section>
          )}
        </div>
      )}
      {tx && <TxDrawer id={tx} onClose={() => setTx(null)} />}
    </Drawer>
  )
}

export type { App }
