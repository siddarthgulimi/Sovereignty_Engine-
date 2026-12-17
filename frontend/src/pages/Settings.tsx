import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Save, Copy, KeyRound } from 'lucide-react'
import { api, ago, fmtDate, fmtNum } from '../api'
import { useAuth } from '../App'
import type { App, Catalog, Policy, QuotaEvent, QuotaLimits, QuotaStatus } from '../types'
import { Badge, Button, Card, ErrorBox, KV, ListInput, Modal, PageHeader, Select, Spinner, Tabs, useLoad, useToast } from '../components/ui'
import { UsageBar } from '../components/charts'

type AppResp = { app: App; role: string; can: Record<string, boolean> }

export default function Settings() {
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') || 'spec'
  const { data, error, reload } = useLoad(() => api.get<AppResp>('/app'), [])
  if (!data) return error ? <ErrorBox error={error} /> : <Spinner />
  return (
    <div>
      <PageHeader title="App specs, credentials & usage quotas" subtitle={<>Settings for <b>{data.app.app_name}</b> only. Other workspaces are not visible from here. Your role: <b>{data.role.replace('_', ' ')}</b>.</>} />
      <Tabs value={tab} onChange={t => setParams({ tab: t })} tabs={[['spec', 'App specification'], ['policy', 'Jurisdiction & policy'], ['keys', 'Credentials & keys'], ['quota', 'Usage quotas']]} />
      {tab === 'spec' && <Spec app={data.app} can={data.can.configure} onSaved={reload} />}
      {tab === 'policy' && <PolicyEditor app={data.app} can={data.can.configure} onSaved={reload} />}
      {tab === 'tags' && <div className="card p-5 text-sm">Dataset tags are now ATAGs. Manage them on the <a className="text-blue-700 underline" href="#/atag">ATAG manager</a> page.</div>}
      {tab === 'keys' && <Keys app={data.app} can={data.can.keys} onSaved={reload} />}
      {tab === 'quota' && <Quota />}
    </div>
  )
}

function Spec({ app, can, onSaved }: { app: App; can: boolean; onSaved: () => void }) {
  const toast = useToast()
  const { refresh } = useAuth()
  const [f, setF] = useState({ app_name: app.app_name, description: app.description, owner: app.owner, team: app.team, environment: app.environment, app_type: app.app_type, color: app.color })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try { await api.put('/app/spec', f); toast('ok', 'App specification saved'); onSaved(); refresh() } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  const field = (k: keyof typeof f, label: string, wide = false) => (
    <div className={wide ? 'md:col-span-2' : ''}><label className="label">{label}</label>
      {k === 'description' ? <textarea className="input" rows={3} disabled={!can} value={f[k]} onChange={e => setF({ ...f, [k]: e.target.value })} />
        : <input className="input" disabled={!can} value={f[k]} onChange={e => setF({ ...f, [k]: e.target.value })} />}</div>
  )
  return (
    <div className="grid gap-6 xl:grid-cols-3">
      <Card title="Specification" className="xl:col-span-2" actions={can && <Button variant="primary" size="sm" busy={busy} onClick={save}><Save className="h-3.5 w-3.5" />Save</Button>}>
        <div className="grid gap-4 md:grid-cols-2">
          {field('app_name', 'App name')}{field('owner', 'Owner')}{field('description', 'Description', true)}{field('team', 'Team')}
          <div><label className="label">Environment</label><Select className="w-full" value={f.environment} onChange={v => setF({ ...f, environment: v })} options={['production', 'staging', 'sandbox']} /></div>
          <div><label className="label">App type</label><Select className="w-full" value={f.app_type} onChange={v => setF({ ...f, app_type: v })} options={['web', 'mobile', 'standalone', 'api', 'batch']} /></div>
          <div><label className="label">Colour</label><input type="color" disabled={!can} className="h-9 w-16 rounded border border-slate-300" value={f.color} onChange={e => setF({ ...f, color: e.target.value })} /></div>
        </div>
        {!can && <p className="mt-4 text-xs text-slate-500">Read only: app owners and team admins can edit the specification.</p>}
      </Card>
      <Card title="Workspace identity">
        <KV rows={[['App id', <span className="mono">{app.app_id}</span>], ['Jurisdiction', app.policy.jurisdiction_name], ['Compliance', app.policy.compliance_profile.join(', ') || '—'],
          ['Plan', `${app.quota.plan} (${app.quota.mode} limits)`], ['Created', fmtDate(app.created_at)], ['Updated', fmtDate(app.updated_at)]]} />
      </Card>
    </div>
  )
}

function PolicyEditor({ app, can, onSaved }: { app: App; can: boolean; onSaved: () => void }) {
  const toast = useToast()
  const cat = useLoad(() => api.get<Catalog>('/catalog'), [])
  const [p, setP] = useState<Policy>(app.policy)
  const [busy, setBusy] = useState(false)
  useEffect(() => setP(app.policy), [app])
  const save = async () => {
    setBusy(true)
    try { await api.put('/app/policy', p); toast('ok', 'Policy saved; the Degree of Sovereignty was recomputed'); onSaved() } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  const countries = Object.keys(cat.data?.countries || {}).filter(c => c !== 'UNKNOWN')
  const states = Array.from(new Set((cat.data?.regions || []).filter(r => p.allowed_countries.includes(r.country)).map(r => r.state))).sort()
  const regions = (cat.data?.regions || []).filter(r => p.allowed_countries.includes(r.country)).map(r => `${r.provider}:${r.code}`)
  const providers = (cat.data?.providers || []).map(x => x.id)
  const hosts = (cat.data?.third_parties || []).map(t => t.host)
  const row = (label: string, help: string, el: React.ReactNode) => (
    <div className="grid gap-2 border-b border-slate-100 py-4 md:grid-cols-3"><div><div className="text-sm font-medium">{label}</div><div className="text-xs text-slate-500">{help}</div></div><div className="md:col-span-2">{el}</div></div>
  )
  return (
    <Card title="Sovereignty policy" subtitle="The rules the embedded engine applies to every transmission and storage asset of this app" actions={can && <Button variant="primary" size="sm" busy={busy} onClick={save}><Save className="h-3.5 w-3.5" />Save policy</Button>}>
      {row('Jurisdiction name', 'Shown in reasons and reports', <input className="input" disabled={!can} value={p.jurisdiction_name} onChange={e => setP({ ...p, jurisdiction_name: e.target.value })} />)}
      {row('Allowed countries', 'Data, replicas, backups, compute and keys must stay here (ISO codes)', <ListInput disabled={!can} value={p.allowed_countries} onChange={v => setP({ ...p, allowed_countries: v })} options={countries} />)}
      {row('Allowed states (optional)', 'State-level residency; leave empty for country-level only', <ListInput disabled={!can} value={p.allowed_states || []} onChange={v => setP({ ...p, allowed_states: v })} options={states} />)}
      {row('Approved cloud providers', 'Transfers to any other provider are flagged (TX-CLD-001)', <ListInput disabled={!can} value={p.allowed_providers} onChange={v => setP({ ...p, allowed_providers: v })} options={providers} />)}
      {row('Approved regions (optional)', 'Restrict to specific provider regions; empty = any region of an approved provider in the jurisdiction', <ListInput disabled={!can} value={p.allowed_regions || []} onChange={v => setP({ ...p, allowed_regions: v })} options={regions} />)}
      {row('Approved third-party processors', 'External hosts that may receive data (TX-3P-001 otherwise)', <ListInput disabled={!can} value={p.approved_processors || []} onChange={v => setP({ ...p, approved_processors: v })} placeholder="host, press Enter" />)}
      {hosts.length > 0 && can && <div className="-mt-2 mb-2 text-[11px] text-slate-400 md:ml-[33%]">Known hosts: {hosts.join(', ')}</div>}
      {row('Key custody requirement', 'Who must hold encryption keys', <Select disabled={!can} className="w-full" value={p.key_custody} onChange={v => setP({ ...p, key_custody: v })} options={[['any', 'Any key type'], ['provider_managed', 'Provider-managed is acceptable'], ['in_jurisdiction_kms', 'Customer-managed KMS in jurisdiction'], ['hsm', 'HSM in jurisdiction']]} />)}
      {row('Minimum TLS', 'Older transit encryption is flagged (TX-ENC-002)', <Select className="w-full" value={p.min_tls} onChange={v => setP({ ...p, min_tls: v })} options={['1.2', '1.3']} />)}
      {row('Sensitive data classes', 'Raise severity and weight in the score', <ListInput disabled={!can} value={p.sensitive_classes} onChange={v => setP({ ...p, sensitive_classes: v })} options={['PII', 'PHI', 'FINANCIAL', 'GOV_SECRET', 'BIOMETRIC', 'INTERNAL']} />)}
      {row('Required sovereignty labels', 'Labels every sensitive dataset tag must carry (TX-TAG-003)', <ListInput disabled={!can} value={p.required_tags} onChange={v => setP({ ...p, required_tags: v })} placeholder="label key, press Enter" />)}
      {row('Compliance profile', 'Frameworks this app is assessed for', <ListInput disabled={!can} value={p.compliance_profile} onChange={v => setP({ ...p, compliance_profile: v })} placeholder="e.g. DPDP-2023" />)}
      {row('Enforcement mode', 'Monitor flags only; Enforce marks HIGH/CRITICAL transfers BLOCKED', <Select className="w-full" value={p.enforcement} onChange={v => setP({ ...p, enforcement: v as Policy['enforcement'] })} options={[['monitor', 'Monitor (flag only)'], ['enforce', 'Enforce (block high-risk transfers)']]} />)}
      {row('Volume anomaly', 'Flag a transfer larger than factor × route median and at least this many MB', (
        <div className="flex gap-3"><input className="input" type="number" step="0.5" disabled={!can} value={p.volume_anomaly_factor} onChange={e => setP({ ...p, volume_anomaly_factor: Number(e.target.value) })} />
          <input className="input" type="number" disabled={!can} value={p.volume_anomaly_min_mb} onChange={e => setP({ ...p, volume_anomaly_min_mb: Number(e.target.value) })} />
          <input className="input" type="number" disabled={!can} title="Untagged high-volume threshold (MB)" value={p.untagged_high_volume_mb} onChange={e => setP({ ...p, untagged_high_volume_mb: Number(e.target.value) })} /></div>
      ))}
    </Card>
  )
}

function Keys({ app, can, onSaved }: { app: App; can: boolean; onSaved: () => void }) {
  const toast = useToast()
  const { me } = useAuth()
  const [kind, setKind] = useState('ingest_key')
  const [label, setLabel] = useState('')
  const [secret, setSecret] = useState('')
  const create = async () => {
    try { const r = await api.post<{ secret: string }>('/app/keys', { kind, label }); setSecret(r.secret); setLabel(''); onSaved() } catch (e) { toast('err', String((e as Error).message)) }
  }
  const revoke = async (id: string) => {
    if (!confirm('Revoke this key? Connectors using it will be rejected immediately.')) return
    try { await api.del('/app/keys/' + id); toast('ok', 'Key revoked'); onSaved() } catch (e) { toast('err', String((e as Error).message)) }
  }
  const myGrant = me?.user.grants.find(g => g.app_id === app.app_id)
  return (
    <div className="grid gap-6 xl:grid-cols-3">
      <Card title="Machine credentials (API & telemetry keys)" subtitle="Each key is scoped to this app only. Secrets are stored as SHA-256 hashes." className="xl:col-span-2" pad={false}>
        {can && (
          <div className="flex flex-wrap items-end gap-3 border-b border-slate-100 px-5 py-4">
            <div><label className="label">Type</label><Select value={kind} onChange={setKind} options={[['ingest_key', 'Ingest (telemetry connector)'], ['read_key', 'Read (reporting)']]} /></div>
            <div className="min-w-[200px] flex-1"><label className="label">Label</label><input className="input" placeholder="e.g. vpc-flowlog-collector" value={label} onChange={e => setLabel(e.target.value)} /></div>
            <Button variant="primary" onClick={create}><KeyRound className="h-4 w-4" />Create key</Button>
          </div>
        )}
        <table className="tbl"><thead><tr><th>Label</th><th>Type</th><th>Key</th><th>Scopes</th><th>Created</th><th>Last used</th><th /></tr></thead>
          <tbody>{app.keys.map(k => (
            <tr key={k.credential_id} className={k.revoked ? 'opacity-50' : ''}>
              <td className="font-medium">{k.principal}</td><td className="text-xs">{k.kind === 'ingest_key' ? 'ingest' : 'read'}</td>
              <td className="mono text-xs">{k.key_prefix}…</td><td className="text-xs">{k.scopes.join(', ')}</td>
              <td className="text-xs text-slate-500">{fmtDate(k.created_at)}{k.created_by ? ` · ${k.created_by}` : ''}</td><td className="text-xs text-slate-500">{k.last_used_at ? ago(k.last_used_at) : 'never'}</td>
              <td className="text-right">{k.revoked ? <Badge className="bg-slate-100 text-slate-500 ring-slate-200">revoked</Badge> : can && <Button size="sm" variant="danger" onClick={() => revoke(k.credential_id)}>Revoke</Button>}</td>
            </tr>))}</tbody></table>
      </Card>
      <div className="space-y-6">
        <Card title="Your credential for this workspace">
          {myGrant ? <KV rows={[['Credential', <span className="mono text-xs">{myGrant.credential_id}</span>], ['Role', myGrant.role.replace('_', ' ')], ['Scopes', myGrant.scopes.join(', ')], ['Granted', fmtDate(myGrant.created_at)]]} />
            : <p className="text-sm text-slate-600">You are a <b>team admin</b>: you can enter every workspace.</p>}
        </Card>
        <Card title="Connector quick start">
          <p className="mb-2 text-xs text-slate-500">Send a flow from any machine that can reach this app:</p>
          <pre className="mono overflow-x-auto rounded-lg bg-slate-900 p-3 text-[11px] leading-relaxed text-slate-100">{`curl -X POST ${location.origin}/api/v1/ingest/transmissions \\
 -H "X-API-Key: <ingest key>" -H "Content-Type: application/json" \\
 -d '{"kind":"replication",
  "source":{"provider":"aws","region":"ap-south-1"},
  "destination":{"provider":"aws","region":"us-east-1"},
  "protocol":"HTTPS","port":443,"encrypted":true,
  "tls_version":"1.3","bytes":52428800,
  "dataset_tag":"${app.tags[0]?.tag || 'your-tag'}"}'`}</pre>
        </Card>
      </div>
      <Modal open={!!secret} onClose={() => setSecret('')} title="New key created" footer={<Button variant="primary" onClick={() => setSecret('')}>Done</Button>}>
        <p className="mb-3 text-sm">Copy this secret now. It is shown only once.</p>
        <div className="flex items-center gap-2"><div className="mono flex-1 break-all rounded-lg bg-slate-100 p-3 text-xs">{secret}</div>
          <Button size="sm" onClick={() => { navigator.clipboard?.writeText(secret); toast('ok', 'Copied') }}><Copy className="h-3.5 w-3.5" /></Button></div>
      </Modal>
    </div>
  )
}

function Quota() {
  const toast = useToast()
  const { refresh } = useAuth()
  const { data, error, reload } = useLoad(() => api.get<{ counters: QuotaStatus[]; plan: string; mode: string; limits: QuotaLimits; usage: Record<string, number>; events: QuotaEvent[]; can_edit: boolean }>('/app/quota'), [])
  const [lim, setLim] = useState<QuotaLimits | null>(null)
  const [mode, setMode] = useState('hard')
  const [plan, setPlan] = useState('')
  useEffect(() => { if (data) { setLim(data.limits); setMode(data.mode); setPlan(data.plan) } }, [data])
  if (!data || !lim) return error ? <ErrorBox error={error} /> : <Spinner />
  const save = async () => {
    try { await api.put('/app/quota', { plan, mode, limits: lim }); toast('ok', 'Quota updated'); reload(); refresh() } catch (e) { toast('err', String((e as Error).message)) }
  }
  const fields: [keyof QuotaLimits, string][] = [['events_per_month', 'Telemetry events / month'], ['events_per_day', 'Telemetry events / day'], ['flow_evaluations_per_month', 'Flow evaluations / month'],
    ['scan_runs_per_day', 'Storage scan runs / day'], ['max_monitored_assets', 'Max monitored assets'], ['rate_per_minute', 'Rate limit (requests / minute)']]
  const kindStyle: Record<string, string> = { warning_80: 'bg-amber-50 text-amber-800 ring-amber-200', warning_95: 'bg-orange-50 text-orange-700 ring-orange-200', exhausted: 'bg-red-50 text-red-700 ring-red-200',
    rejected: 'bg-red-600 text-white ring-red-600', rate_limited: 'bg-red-50 text-red-700 ring-red-200', overage: 'bg-violet-50 text-violet-700 ring-violet-200', limit_changed: 'bg-slate-50 text-slate-600 ring-slate-200' }
  return (
    <div className="grid gap-6 xl:grid-cols-3">
      <Card title="Current usage" subtitle={`${data.plan} plan · ${data.mode === 'hard' ? 'hard limits: requests over the limit are rejected (HTTP 429)' : 'soft limits: usage continues and is recorded as overage'}`} className="xl:col-span-2">
        <div className="grid gap-5 md:grid-cols-2">{data.counters.map(q => (
          <div key={q.counter}><UsageBar q={q} /><div className="mt-1 text-[11px] text-slate-400">{q.counter === 'rate_per_minute' ? 'token bucket, refills continuously' : q.counter === 'max_monitored_assets' ? 'frees up when a store is removed' : q.resets_at ? 'resets ' + fmtDate(q.resets_at) + ' UTC' : ''}</div></div>
        ))}</div>
        <div className="mt-5 flex gap-6 text-xs text-slate-500"><span>Rejected requests: <b className="text-ink">{fmtNum(data.usage.rejected_total || 0)}</b></span><span>Overage units: <b className="text-ink">{fmtNum(data.usage.overage_total || 0)}</b></span><span>Warnings fire at 80%, 95% and 100% of each window.</span></div>
      </Card>
      <Card title="Limits" subtitle={data.can_edit ? 'Team admins can change plan limits' : 'Only team admins can change limits'} actions={data.can_edit && <Button size="sm" variant="primary" onClick={save}><Save className="h-3.5 w-3.5" />Save</Button>}>
        <div className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <div><label className="label">Plan</label><input className="input" disabled={!data.can_edit} value={plan} onChange={e => setPlan(e.target.value)} /></div>
            <div><label className="label">Mode</label><Select className="w-full" value={mode} onChange={v => data.can_edit && setMode(v)} options={[['hard', 'Hard (reject)'], ['soft', 'Soft (overage)']]} /></div>
          </div>
          {fields.map(([k, l]) => <div key={k}><label className="label">{l}</label><input className="input" type="number" min={0} disabled={!data.can_edit} value={lim[k]} onChange={e => setLim({ ...lim, [k]: Number(e.target.value) })} /></div>)}
          <p className="text-[11px] text-slate-400">0 = unlimited.</p>
        </div>
      </Card>
      <Card title="Quota events" subtitle="Warnings, rejections and limit changes (also in the audit trail)" className="xl:col-span-3" pad={false}>
        {data.events.length === 0 ? <div className="p-6 text-sm text-slate-500">No quota events yet.</div> : (
          <table className="tbl"><thead><tr><th>When</th><th>Event</th><th>Counter</th><th className="text-right">Used / limit</th><th>Detail</th><th>By</th></tr></thead>
            <tbody>{data.events.slice(0, 60).map((e, i) => (
              <tr key={i}><td className="whitespace-nowrap text-xs text-slate-500">{fmtDate(e.at)}</td><td><Badge className={kindStyle[e.kind] || kindStyle.limit_changed}>{e.kind.replace('_', ' ')}</Badge></td>
                <td className="mono text-xs">{e.counter}</td><td className="whitespace-nowrap text-right text-xs">{e.limit ? `${fmtNum(e.used)} / ${fmtNum(e.limit)}` : '—'}</td><td className="text-xs text-slate-600">{e.message}</td><td className="text-xs">{e.principal}</td></tr>
            ))}</tbody></table>
        )}
      </Card>
    </div>
  )
}
