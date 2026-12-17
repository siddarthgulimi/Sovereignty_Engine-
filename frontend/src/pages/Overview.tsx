import { Link } from 'react-router-dom'
import { ArrowLeftRight, Database, Flag as FlagIcon, ShieldAlert, ArrowRight, TrendingUp, TrendingDown, Radio } from 'lucide-react'
import { api, ago, fmtNum } from '../api'
import type { Overview as OV } from '../types'
import { Card, ErrorBox, PageHeader, SeverityBadge, Spinner, Stat, TierBadge, useLoad, Badge } from '../components/ui'
import { LineChart, ScoreGauge, StackedBars, UsageBar } from '../components/charts'

export default function Overview() {
  const { data, error, loading } = useLoad(() => api.get<OV>('/overview'), [])
  if (loading && !data) return <Spinner />
  if (!data) return <ErrorBox error={error} />
  const a = data.assessment
  const delta = data.previous_score !== undefined ? a.score - data.previous_score : null
  const flagged14 = data.flow_days.reduce((s, d) => s + d.flagged + d.blocked, 0)
  const total14 = data.flow_days.reduce((s, d) => s + d.compliant + d.flagged + d.blocked, 0)
  const openTotal = Object.values(data.open_by_severity).reduce((s, v) => s + v, 0)

  return (
    <div>
      <PageHeader title="Overview" subtitle={<>{data.app.description}</>}
        actions={data.live_feed ? <Badge className="bg-emerald-50 text-emerald-700 ring-emerald-200"><Radio className="h-3 w-3" />live feed on</Badge> : null} />

      <div className="grid items-start gap-5 xl:grid-cols-3">
        <Card title="Degree of Sovereignty" subtitle={`Computed ${ago(a.computed_at)} over the last ${a.window_days} days`} className=""
          actions={<Link to="/flags" className="text-xs font-medium text-blue-600">Why?</Link>}>
          <div className="flex flex-col items-center">
            <ScoreGauge score={a.score} size={240} />
            <div className="mt-1 flex items-center gap-2"><TierBadge tier={a.tier} label={a.tier_label} />
              {delta !== null && <span className={`inline-flex items-center gap-1 text-xs font-medium ${delta >= 0 ? 'text-emerald-600' : 'text-red-600'}`}>{delta >= 0 ? <TrendingUp className="h-3.5 w-3.5" /> : <TrendingDown className="h-3.5 w-3.5" />}{delta >= 0 ? '+' : ''}{delta.toFixed(1)} vs 7 days ago</span>}
            </div>
          </div>
          <div className="mt-6 space-y-3">
            {a.subscores.map(s => (
              <div key={s.key}>
                <div className="mb-1 flex justify-between text-xs"><span className="font-medium text-slate-700">{s.label} <span className="font-normal text-slate-400">· weight {s.weight}</span></span><span className="font-semibold">{s.score.toFixed(1)}</span></div>
                <div className="h-2 overflow-hidden rounded-full bg-slate-100"><div className="h-full rounded-full" style={{ width: `${s.score}%`, background: s.score >= 90 ? '#059669' : s.score >= 70 ? '#0d9488' : s.score >= 50 ? '#d97706' : '#dc2626' }} /></div>
                <div className="mt-0.5 text-[11px] text-slate-400">{s.summary}</div>
              </div>
            ))}
          </div>
          {a.caps && a.caps.length > 0 && <div className="mt-4 rounded-lg border border-amber-200 bg-amber-50 p-3 text-xs text-amber-800">{a.caps.map(c => <div key={c}>{c}</div>)}</div>}
          {a.reasons && a.reasons.length > 0 && (
            <div className="mt-5">
              <div className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Biggest deductions</div>
              <ul className="space-y-1.5 text-xs">
                {a.reasons.slice(0, 5).map((r, i) => (
                  <li key={i} className="flex gap-2"><span className="w-10 shrink-0 text-right font-semibold text-red-600">{r.points.toFixed(1)}</span><span className="text-slate-600"><span className="mono text-[10px] text-slate-400">{r.code}</span> {r.detail}</span></li>
                ))}
              </ul>
            </div>
          )}
        </Card>

        <div className="space-y-5 xl:col-span-2">
        <div className="grid grid-cols-2 gap-5 xl:col-span-2 xl:grid-cols-4">
          <Stat label="Secure stores" value={a.stats.assets_secure ?? 0} tone="good" icon={<Database className="h-4 w-4" />} hint={`of ${a.stats.assets ?? 0} monitored`} />
          <Stat label="Insecure stores" value={a.stats.assets_insecure ?? 0} tone={(a.stats.assets_insecure ?? 0) > 0 ? 'bad' : 'good'} icon={<ShieldAlert className="h-4 w-4" />} hint={<Link to="/storage" className="text-blue-600">Inspect stores →</Link>} />
          <Stat label="Flagged transfers" value={fmtNum(flagged14)} tone={flagged14 ? 'warn' : 'good'} icon={<ArrowLeftRight className="h-4 w-4" />} hint={`of ${fmtNum(total14)} in 14 days`} />
          <Stat label="Open flags" value={openTotal} tone={data.open_by_severity.CRITICAL ? 'bad' : openTotal ? 'warn' : 'good'} icon={<FlagIcon className="h-4 w-4" />}
            hint={['CRITICAL', 'HIGH', 'MEDIUM', 'LOW'].filter(s => data.open_by_severity[s]).map(s => `${data.open_by_severity[s]} ${s.toLowerCase()}`).join(' · ') || 'none'} />
        </div>

        <Card title="Transmissions, last 14 days" subtitle="Each evaluated cross-cloud / inter-region transfer" 
          actions={<Link to="/transmissions" className="text-xs font-medium text-blue-600">Open</Link>}>
          <StackedBars data={data.flow_days} height={170} series={[
            { key: 'compliant', label: 'Compliant', color: '#93c5fd' },
            { key: 'flagged', label: 'Flagged', color: '#f59e0b' },
            { key: 'blocked', label: 'Blocked (enforce mode)', color: '#dc2626' },
          ]} />
        </Card>

        </div>

        <Card title="Usage quota" subtitle={`${data.quota_plan} plan · ${data.quota_mode} limits`} actions={<Link to="/settings?tab=quota" className="text-xs font-medium text-blue-600">Manage</Link>}>
          <div className="space-y-3.5">{data.quota.filter(q => q.counter !== 'rate_per_minute').map(q => <UsageBar key={q.counter} q={q} />)}</div>
        </Card>

        <Card title="Score trend, 30 days" className="xl:col-span-2">
          <LineChart points={data.trend.map(t => ({ x: t.day, y: t.score }))} height={170} />
        </Card>

        <Card title="Highest-priority open flags" className="xl:col-span-2" pad={false} actions={<Link to="/flags" className="text-xs font-medium text-blue-600">All flags</Link>}>
          {data.top_flags.length === 0 ? <div className="p-8 text-center text-sm text-slate-500">No open flags. 🎉</div> : (
            <ul className="divide-y divide-slate-100">
              {data.top_flags.map(f => (
                <li key={f.flag_id}>
                  <Link to={`/flags?open=${f.flag_id}`} className="flex items-start gap-3 px-5 py-3 hover:bg-slate-50">
                    <SeverityBadge s={f.severity} />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-medium">{f.title}</div>
                      <div className="truncate text-xs text-slate-500">{f.subject_label} · {f.occurrences}× · last {ago(f.last_seen)}</div>
                    </div>
                    <span className="mono text-[11px] text-slate-400">{f.rule_id}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <Card title="Most-flagged routes (14 days)" pad={false}>
          {data.top_routes.length === 0 ? <div className="p-8 text-center text-sm text-slate-500">No flagged routes</div> : (
            <ul className="divide-y divide-slate-100">
              {data.top_routes.map(r => (
                <li key={r.route} className="px-5 py-3">
                  <div className="flex items-center justify-between gap-2"><SeverityBadge s={r.severity} /><span className="text-xs font-semibold">{r.count}×</span></div>
                  <div className="mt-1.5 flex items-center gap-1.5 text-xs text-slate-600"><span className="truncate">{r.from}</span><ArrowRight className="h-3 w-3 shrink-0" /><span className="truncate">{r.to}</span></div>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
      {data.last_scan && <p className="mt-6 text-xs text-slate-400">Last storage scan {ago(data.last_scan.at)} by {data.last_scan.by}: {data.last_scan.assets} assets, {data.last_scan.secure} SECURE, {data.last_scan.insecure} INSECURE.</p>}
    </div>
  )
}
