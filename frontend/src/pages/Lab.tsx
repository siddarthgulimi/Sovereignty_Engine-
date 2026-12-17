import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Play, Radio, Square, ArrowRightLeft, Database, Gauge, CheckCircle2, Tag as TagIcon } from 'lucide-react'
import { api } from '../api'
import type { Scenario, ScenarioResult } from '../types'
import { Badge, Button, Card, cx, ErrorBox, PageHeader, Select, Spinner, useLoad, useToast, VerdictBadge } from '../components/ui'

const AREA_ICON: Record<string, JSX.Element> = { transmission: <ArrowRightLeft className="h-4 w-4" />, storage: <Database className="h-4 w-4" />, quota: <Gauge className="h-4 w-4" />, baseline: <CheckCircle2 className="h-4 w-4" />, atag: <TagIcon className="h-4 w-4" /> }

export default function Lab() {
  const toast = useToast()
  const { data, error, reload } = useLoad(() => api.get<{ scenarios: Scenario[]; live_feed: boolean }>('/scenarios'), [])
  const app = useLoad(() => api.get<{ can: Record<string, boolean> }>('/app'), [])
  const [running, setRunning] = useState('')
  const [results, setResults] = useState<ScenarioResult[]>([])
  const [interval, setIntervalS] = useState('3')
  const can = !!app.data?.can.simulate

  const run = async (id: string) => {
    setRunning(id)
    try {
      const r = await api.post<ScenarioResult>(`/scenarios/${id}/run`)
      setResults(x => [r, ...x].slice(0, 8))
      if (r.quota_error) toast('err', 'Quota: ' + r.quota_error.message)
      else toast('ok', `${r.scenario.title}: score ${r.score_before.toFixed(1)} → ${r.score_after.toFixed(1)}`)
    } catch (e) { toast('err', String((e as Error).message)) } finally { setRunning('') }
  }
  const live = async (on: boolean) => {
    try { await api.post('/simulation/live', { on, seconds: Number(interval) }); toast('info', on ? 'Live feed started' : 'Live feed stopped'); reload() } catch (e) { toast('err', String((e as Error).message)) }
  }
  if (!data) return error ? <ErrorBox error={error} /> : <Spinner />
  const groups = ['baseline', 'atag', 'transmission', 'storage', 'quota']
  return (
    <div>
      <PageHeader title="Scenario lab" subtitle="Trigger realistic events through the same pipeline real connectors use (quota metering → engine evaluation → flag history → re-scoring), then inspect exactly what fired and why." />
      {!can && <div className="mb-6 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800">Your role is read-only in this workspace. Analysts, app owners and team admins can run scenarios.</div>}
      <Card title="Live telemetry feed" subtitle="Generates a mostly compliant stream with occasional violations, metered against this app's quota" className="mb-6"
        actions={data.live_feed ? <Badge className="bg-emerald-50 text-emerald-700 ring-emerald-200"><Radio className="h-3 w-3 animate-pulse" />running</Badge> : <Badge className="bg-slate-50 text-slate-500 ring-slate-200">stopped</Badge>}>
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-sm text-slate-600">One event every</span>
          <Select value={interval} onChange={setIntervalS} options={[['1', '1 second'], ['3', '3 seconds'], ['10', '10 seconds'], ['30', '30 seconds']]} />
          {data.live_feed ? <Button variant="danger" disabled={!can} onClick={() => live(false)}><Square className="h-4 w-4" />Stop</Button>
            : <Button variant="primary" disabled={!can} onClick={() => live(true)}><Radio className="h-4 w-4" />Start live feed</Button>}
          <span className="text-xs text-slate-500">The feed pauses automatically if a hard quota is reached.</span>
        </div>
      </Card>
      <div className="grid gap-6 xl:grid-cols-5">
        <div className="space-y-6 xl:col-span-3">
          {groups.map(g => {
            const list = data.scenarios.filter(s => s.area === g)
            if (!list.length) return null
            return (
              <Card key={g} title={<span className="flex items-center gap-2 capitalize">{AREA_ICON[g]}{g === 'baseline' ? 'Baseline' : g === 'atag' ? 'ATAG scenarios' : g + ' scenarios'}</span>} pad={false}>
                <ul className="divide-y divide-slate-100">
                  {list.map(s => (
                    <li key={s.id} className="flex items-start gap-4 px-5 py-4">
                      <div className="min-w-0 flex-1">
                        <div className="text-sm font-medium">{s.title}</div>
                        <div className="mt-0.5 text-xs text-slate-500">{s.description}</div>
                        {s.expect && <div className="mt-1.5 flex flex-wrap gap-1">{s.expect.map(e => <span key={e} className="mono rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">{e}</span>)}</div>}
                      </div>
                      <Button size="sm" variant={g === 'baseline' ? 'secondary' : 'primary'} disabled={!can} busy={running === s.id} onClick={() => run(s.id)}><Play className="h-3.5 w-3.5" />Run</Button>
                    </li>
                  ))}
                </ul>
              </Card>
            )
          })}
        </div>
        <div className="xl:col-span-2">
          <Card title="Results" subtitle="Most recent first">
            {results.length === 0 ? <p className="text-sm text-slate-500">Run a scenario to see what the engine flagged.</p> : (
              <div className="space-y-4">
                {results.map((r, i) => (
                  <div key={i} className={cx('rounded-lg border p-4', r.quota_error ? 'border-red-200' : 'border-slate-200')}>
                    <div className="flex items-start justify-between gap-2"><div className="text-sm font-semibold">{r.scenario.title}</div>
                      <span className={cx('whitespace-nowrap text-xs font-semibold', r.score_after >= r.score_before ? 'text-emerald-700' : 'text-red-700')}>{r.score_before.toFixed(1)} → {r.score_after.toFixed(1)}</span></div>
                    {r.sent > 0 && <div className="mt-1 text-xs text-slate-500">Sent {r.sent} · accepted {r.accepted} · flagged {r.flagged}</div>}
                    {Object.keys(r.rules).length > 0 && <div className="mt-2 flex flex-wrap gap-1">{Object.entries(r.rules).map(([k, v]) => <span key={k} className={cx('mono rounded px-1.5 py-0.5 text-[10px]', r.scenario.expect?.includes(k) ? 'bg-red-50 text-red-700 ring-1 ring-red-200' : 'bg-slate-100 text-slate-600')}>{k}×{v}</span>)}</div>}
                    {r.notes.map((n, j) => <div key={j} className="mt-1.5 text-xs text-slate-600">{n}</div>)}
                    {r.flows && r.flows.filter(f => f.hits.length).slice(0, 3).map(f => (
                      <div key={f.event.event_id} className="mt-2 rounded-md bg-slate-50 p-2 text-xs">
                        <div className="flex items-center gap-2"><VerdictBadge v={f.verdict} /><span className="truncate">{f.event.source.label} → {f.event.destination.label}</span></div>
                        <div className="mt-1 text-slate-600">{f.hits[0].reason}</div>
                      </div>
                    ))}
                    {r.quota_error && <div className="mt-2 rounded-md bg-red-50 p-2 text-xs text-red-700">{r.quota_error.message}</div>}
                  </div>
                ))}
                <div className="flex gap-3 text-xs"><Link to="/flags" className="text-blue-600">Flag history →</Link><Link to="/transmissions" className="text-blue-600">Transmissions →</Link><Link to="/settings?tab=quota" className="text-blue-600">Quota →</Link></div>
              </div>
            )}
          </Card>
        </div>
      </div>
    </div>
  )
}
