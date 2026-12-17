import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Plus, Trash2, Lock, KeyRound, Tag as TagIcon, CheckCircle2, XCircle, MapPin, ArrowRight } from 'lucide-react'
import { api, ago, fmtBytes } from '../api'
import type { App, ATAGTracker, ATAGView, Catalog, DatasetTag } from '../types'
import { Badge, Button, Card, cx, Drawer, Empty, ErrorBox, KV, ListInput, Modal, PageHeader, SeverityBadge, Select, Spinner, Stat, useLoad, useToast, VerdictBadge } from '../components/ui'

const CLASSES = ['PII', 'PHI', 'FINANCIAL', 'GOV_SECRET', 'BIOMETRIC', 'INTERNAL', 'PUBLIC']
const KIND_LABEL: Record<string, string> = { primary: 'Primary', replica: 'Replica', backup: 'Backup', compute: 'Compute', cache: 'Cache / memory', destination: 'Sent to' }

const statusStyle: Record<string, string> = {
  VIOLATED: 'bg-red-50 text-red-700 ring-red-200',
  OK: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
  UNUSED: 'bg-slate-50 text-slate-500 ring-slate-200',
}

function jur(j: string, countries: Record<string, string>) {
  const [c, s] = j.split(':')
  const name = countries[c] || c
  return s ? `${s}, ${name}` : name
}

export default function ATAG() {
  const toast = useToast()
  const { data, error, reload } = useLoad(() => api.get<ATAGTracker>('/atags?days=30'), [])
  const app = useLoad(() => api.get<{ app: App; can: Record<string, boolean> }>('/app'), [])
  const cat = useLoad(() => api.get<Catalog>('/catalog'), [])
  const [sel, setSel] = useState<string | null>(null)
  const [edit, setEdit] = useState<DatasetTag | null>(null)
  const can = app.data?.can?.configure
  const countries = cat.data?.countries || {}

  if (!data || !app.data) return error || app.error ? <ErrorBox error={error || app.error} /> : <Spinner />
  const a = app.data.app
  const violated = data.atags.filter(v => v.status === 'VIOLATED').length
  const current = data.atags.find(v => v.atag.tag === sel) || null
  const unregistered = Object.entries(data.unregistered_tags || {})

  const blank = (): DatasetTag => ({
    tag: '', dataset_name: '', workload_name: '', data_class: 'PII', origin_jurisdiction: a.policy.allowed_countries[0] || '',
    allowed_jurisdictions: [...a.policy.allowed_countries], allowed_clouds: [], requires_encryption_in_transit: true, requires_sovereign_kms: false,
    residency: '', owner: '', description: '', labels: {},
  })
  const del = async (t: string) => {
    if (!confirm(`Delete ATAG ${t}? Stores and transfers that still carry it will be flagged as unregistered.`)) return
    try { await api.del('/atags/' + encodeURIComponent(t)); toast('ok', 'ATAG deleted'); setSel(null); reload() } catch (e) { toast('err', String((e as Error).message)) }
  }

  return (
    <div>
      <PageHeader title="ATAG manager & tracker"
        subtitle={<>An <b>ATAG</b> (Application &amp; Dataset Sovereignty Tag) says what a dataset is, where it came from, and where it may live or travel. Every storage scan and every transfer is checked against the ATAG it carries.</>}
        actions={can && <Button variant="primary" onClick={() => setEdit(blank())}><Plus className="h-4 w-4" />New ATAG</Button>} />

      <div className="mb-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="ATAGs registered" value={data.atags.length} hint={`${data.atags.filter(v => a.policy.sensitive_classes.includes(v.atag.data_class)).length} on sensitive data`} icon={<TagIcon className="h-4 w-4" />} />
        <Stat label="ATAGs with violations" value={violated} tone={violated ? 'bad' : 'good'} hint="open flags naming the ATAG" />
        <Stat label="ATAG coverage" value={`${data.coverage_pct}%`} tone={data.coverage_pct >= 95 ? 'good' : 'warn'} hint={`stores and transfers (${data.window_days} days)`} />
        <Stat label="Missing ATAG" value={data.untagged_assets.length + data.untagged_flows} tone={data.untagged_assets.length + data.untagged_flows ? 'warn' : 'good'}
          hint={`${data.untagged_assets.length} store(s), ${data.untagged_flows} transfer(s)`} />
      </div>

      <Card title="Registered ATAGs" subtitle="Click a row to see where the data lives, where it travelled and what it violated." pad={false}>
        {data.atags.length === 0 ? <Empty title="No ATAGs yet" hint="Create one for each dataset or workload you monitor." /> : (
          <div className="overflow-x-auto">
            <table className="tbl">
              <thead><tr><th>ATAG</th><th>Class</th><th>Allowed jurisdictions</th><th>Allowed clouds</th><th>Requires</th><th className="text-right">Stores</th><th className="text-right">Transfers (30d)</th><th>Status</th><th /></tr></thead>
              <tbody>{data.atags.map(v => {
                const t = v.atag
                const sens = a.policy.sensitive_classes.includes(t.data_class)
                return (
                  <tr key={t.tag} className="cursor-pointer" onClick={() => setSel(t.tag)}>
                    <td><div className="mono whitespace-nowrap text-xs font-semibold">{t.tag}</div><div className="text-xs text-slate-500">{t.dataset_name !== t.tag ? t.dataset_name : ''}{t.workload_name ? ` · ${t.workload_name}` : ''}</div></td>
                    <td><Badge className={sens ? 'bg-violet-50 text-violet-700 ring-violet-200' : 'bg-slate-50 text-slate-600 ring-slate-200'}>{t.data_class}</Badge></td>
                    <td className="text-xs">{t.allowed_jurisdictions.map(j => jur(j, countries)).join('; ')}</td>
                    <td className="text-xs">{t.allowed_clouds.length ? t.allowed_clouds.join(', ') : <span className="text-slate-400">any approved</span>}</td>
                    <td><div className="flex gap-1.5 text-slate-500">
                      {t.requires_encryption_in_transit && <span title="Encryption in transit required"><Lock className="h-3.5 w-3.5" /></span>}
                      {t.requires_sovereign_kms && <span title="Sovereign key custody required"><KeyRound className="h-3.5 w-3.5" /></span>}
                    </div></td>
                    <td className="text-right tabular-nums">{v.assets.length}</td>
                    <td className="text-right tabular-nums">{v.flows}{v.flows_flagged > 0 && <span className="text-xs text-red-600"> ({v.flows_flagged} flagged)</span>}</td>
                    <td><Badge className={statusStyle[v.status]}>{v.status === 'VIOLATED' ? `${v.violations.length} violation${v.violations.length === 1 ? '' : 's'}` : v.status.toLowerCase()}</Badge></td>
                    <td className="whitespace-nowrap text-right" onClick={e => e.stopPropagation()}>
                      {can && <><Button size="sm" variant="ghost" onClick={() => setEdit(t)}>Edit</Button><Button size="sm" variant="ghost" title="Delete" onClick={() => del(t.tag)}><Trash2 className="h-3.5 w-3.5" /></Button></>}
                    </td>
                  </tr>
                )
              })}</tbody>
            </table>
          </div>
        )}
      </Card>

      {(data.untagged_assets.length > 0 || data.untagged_flows > 0 || unregistered.length > 0) && (
        <Card className="mt-6" title="Data without a valid ATAG" subtitle="The engine cannot tell where this data may go. Each one raises a tagging flag.">
          <div className="grid gap-6 md:grid-cols-2">
            <div>
              <div className="mb-2 text-xs font-medium uppercase tracking-wide text-slate-500">Stores</div>
              {data.untagged_assets.length === 0 ? <p className="text-sm text-slate-500">Every store carries an ATAG.</p> :
                <ul className="space-y-1.5 text-sm">{data.untagged_assets.map(x => <li key={x.asset_id} className="flex items-center justify-between gap-2"><Link className="text-blue-700 hover:underline" to={`/storage?asset=${x.asset_id}`}>{x.name}</Link><span className="text-xs text-slate-500">{x.where}</span></li>)}</ul>}
            </div>
            <div>
              <div className="mb-2 text-xs font-medium uppercase tracking-wide text-slate-500">Transfers ({data.window_days} days)</div>
              <p className="text-sm">{data.untagged_flows} with no ATAG.</p>
              {unregistered.length > 0 && <p className="mt-1 text-sm">Unregistered ATAGs seen: {unregistered.map(([k, n]) => <span key={k} className="mono mr-2 rounded bg-amber-50 px-1.5 py-0.5 text-xs text-amber-800">{k} ×{n}</span>)}</p>}
              <Link className="mt-2 inline-flex items-center gap-1 text-sm text-blue-700 hover:underline" to="/flags?category=TAGGING">See tagging flags <ArrowRight className="h-3.5 w-3.5" /></Link>
            </div>
          </div>
        </Card>
      )}

      <Card className="mt-6" title="How ATAG tracking works">
        <ol className="grid gap-4 text-sm text-slate-600 md:grid-cols-4">
          <li><b className="text-slate-900">1. Register.</b> Create an ATAG for each dataset or workload: class, origin, allowed jurisdictions and clouds, encryption and key rules.</li>
          <li><b className="text-slate-900">2. Attach.</b> Stores carry it as <span className="mono text-xs">dataset_tag</span>. Transfers carry it too, or name a <span className="mono text-xs">source_asset</span> and inherit it.</li>
          <li><b className="text-slate-900">3. Check.</b> Every scan checks each copy (primary, replicas, backups, compute, cache). Every transfer checks destination, hops, cloud and TLS.</li>
          <li><b className="text-slate-900">4. Act.</b> A mismatch opens a flag with the ATAG as evidence, lowers the Degree of Sovereignty and is written to the audit chain.</li>
        </ol>
      </Card>

      <Drawer open={!!current} onClose={() => setSel(null)} title={current ? <span className="mono">{current.atag.tag}</span> : ''} subtitle={current ? `${current.atag.atag_id} · ${current.atag.dataset_name}` : ''}>
        {current && <ATAGDetail v={current} countries={countries} can={!!can} onEdit={() => setEdit(current.atag)} />}
      </Drawer>
      {edit && <ATAGModal atag={edit} app={a} cat={cat.data} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload() }} />}
    </div>
  )
}

function ATAGDetail({ v, countries, can, onEdit }: { v: ATAGView; countries: Record<string, string>; can: boolean; onEdit: () => void }) {
  const t = v.atag
  const bad = v.locations.filter(l => !l.allowed)
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-2">
        <Badge className={statusStyle[v.status]}>{v.status}</Badge>
        <Badge className="bg-slate-50 text-slate-600 ring-slate-200">{t.data_class}</Badge>
        {v.open_critical > 0 && <Badge className="bg-red-50 text-red-700 ring-red-200">{v.open_critical} critical open</Badge>}
        {can && <Button size="sm" className="ml-auto" onClick={onEdit}>Edit ATAG</Button>}
      </div>
      <KV rows={[
        ['Dataset', t.dataset_name],
        ['Workload', t.workload_name || '—'],
        ['Origin jurisdiction', jur(t.origin_jurisdiction || '', countries) || '—'],
        ['Allowed jurisdictions', t.allowed_jurisdictions.map(j => jur(j, countries)).join('; ')],
        ['Allowed clouds', t.allowed_clouds.length ? t.allowed_clouds.join(', ') : 'any provider approved by the app policy'],
        ['Encryption in transit', t.requires_encryption_in_transit ? 'required (plaintext raises TX-ATG-003, CRITICAL)' : 'policy default'],
        ['Sovereign key custody', t.requires_sovereign_kms ? 'required (customer-managed or HSM key inside the allowed jurisdictions)' : 'not required'],
        ['Owner', t.owner || '—'],
        ['Labels', Object.entries(t.labels || {}).map(([k, x]) => `${k}=${x}`).join(', ') || '—'],
      ]} />

      <div>
        <h3 className="mb-2 text-sm font-semibold">Where this data lives and travelled</h3>
        <p className="mb-2 text-xs text-slate-500">{v.assets.length} store(s) · {v.flows} transfer(s) in 30 days ({fmtBytes(v.bytes_moved)}) · {v.inherited} inherited the ATAG from their source store{v.last_seen ? ` · last seen ${ago(v.last_seen)}` : ''}</p>
        {v.locations.length === 0 ? <p className="text-sm text-slate-500">Not seen yet.</p> : (
          <table className="tbl text-xs">
            <thead><tr><th>Copy / transfer</th><th>Location</th><th>Jurisdiction</th><th className="text-right">Count</th><th>ATAG</th></tr></thead>
            <tbody>{v.locations.slice(0, 40).map((l, i) => (
              <tr key={i} className={cx(!l.allowed && 'bg-red-50/60')}>
                <td>{KIND_LABEL[l.kind] || l.kind}{l.asset ? <span className="text-slate-500"> · {l.asset}</span> : ''}</td>
                <td><div>{l.label}</div><div className="mono text-[10px] text-slate-400">{l.key}</div></td>
                <td>{l.state ? `${l.state}, ` : ''}{countries[l.country] || l.country || '—'}</td>
                <td className="text-right tabular-nums">{l.count}</td>
                <td>{l.allowed ? <CheckCircle2 className="h-4 w-4 text-emerald-600" /> : <XCircle className="h-4 w-4 text-red-600" />}</td>
              </tr>))}</tbody>
          </table>
        )}
        {bad.length > 0 && <p className="mt-2 flex items-center gap-1 text-xs text-red-700"><MapPin className="h-3.5 w-3.5" />{bad.length} location(s) outside what this ATAG or the app policy allows.</p>}
      </div>

      <div>
        <h3 className="mb-2 text-sm font-semibold">Stores carrying this ATAG</h3>
        {v.assets.length === 0 ? <p className="text-sm text-slate-500">None.</p> : (
          <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">{v.assets.map(x => (
            <li key={x.asset_id} className="flex items-center justify-between gap-2 px-3 py-2 text-sm">
              <Link className="text-blue-700 hover:underline" to={`/storage?asset=${x.asset_id}`}>{x.name}</Link>
              <span className="flex items-center gap-2 text-xs text-slate-500">{x.where}{x.verdict && <VerdictBadge v={x.verdict} />}{x.open_atag_flags > 0 && <span className="text-red-600">{x.open_atag_flags} ATAG flag(s)</span>}</span>
            </li>))}</ul>
        )}
      </div>

      <div>
        <h3 className="mb-2 text-sm font-semibold">Open violations</h3>
        {v.violations.length === 0 ? <p className="text-sm text-slate-500">No open ATAG, jurisdiction or residency flags. {v.resolved_flags > 0 && `${v.resolved_flags} resolved.`}</p> : (
          <ul className="space-y-2">{v.violations.map(f => (
            <li key={f.flag_id} className="rounded-lg border border-slate-200 p-3">
              <div className="flex items-start justify-between gap-2">
                <div className="flex items-center gap-2"><SeverityBadge s={f.severity} /><span className="text-sm font-medium">{f.title}</span></div>
                <Link className="shrink-0 text-xs text-blue-700 hover:underline" to={`/flags?open=${f.flag_id}`}>Open flag</Link>
              </div>
              <p className="mt-1 text-xs text-slate-600">{f.root_cause}</p>
              <p className="mt-1 text-[11px] text-slate-400"><span className="mono">{f.rule_id}</span> · {f.subject_label} · {f.occurrences}× · last {ago(f.last_seen)}</p>
            </li>))}</ul>
        )}
      </div>
    </div>
  )
}

function ATAGModal({ atag, app, cat, onClose, onSaved }: { atag: DatasetTag; app: App; cat?: Catalog | null; onClose: () => void; onSaved: () => void }) {
  const toast = useToast()
  const [t, setT] = useState<DatasetTag>({ ...atag, allowed_jurisdictions: atag.allowed_jurisdictions || [], allowed_clouds: atag.allowed_clouds || [] })
  const [labels, setLabels] = useState(Object.entries(atag.labels || {}).filter(([k]) => k !== 'residency').map(([k, v]) => `${k}=${v}`).join(', '))
  const [busy, setBusy] = useState(false)
  const jurOptions = useMemo(() => {
    const out = new Set<string>(app.policy.allowed_countries)
    for (const r of cat?.regions || []) if (app.policy.allowed_countries.includes(r.country) && r.state) out.add(`${r.country}:${r.state}`)
    return [...out].sort()
  }, [app, cat])
  const cloudOptions = useMemo(() => {
    const out: string[] = [...app.policy.allowed_providers]
    for (const r of cat?.regions || []) if (app.policy.allowed_providers.includes(r.provider) && app.policy.allowed_countries.includes(r.country)) out.push(`${r.provider}:${r.code}`)
    return out
  }, [app, cat])
  const save = async () => {
    const l: Record<string, string> = {}
    labels.split(',').map(s => s.trim()).filter(Boolean).forEach(s => { const [k, ...v] = s.split('='); l[k.trim()] = v.join('=').trim() })
    setBusy(true)
    try { await api.put('/atags', { ...t, labels: l }); toast('ok', `ATAG ${t.tag} saved; tagged stores were rescanned`); onSaved() } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  const chk = (k: 'requires_encryption_in_transit' | 'requires_sovereign_kms', label: string, hint: string) => (
    <label className="flex items-start gap-2 text-sm"><input type="checkbox" className="mt-0.5" checked={t[k]} onChange={e => setT({ ...t, [k]: e.target.checked })} /><span>{label}<span className="block text-xs text-slate-500">{hint}</span></span></label>
  )
  return (
    <Modal open onClose={onClose} title={atag.tag ? `Edit ATAG ${atag.tag}` : 'New ATAG'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save} disabled={!t.tag || !t.data_class}>Save ATAG</Button></>}>
      <div className="grid grid-cols-2 gap-3">
        <div><label className="label">Tag key</label><input className="input mono" disabled={!!atag.tag} value={t.tag} onChange={e => setT({ ...t, tag: e.target.value.toLowerCase().replace(/[^a-z0-9._-]/g, '-') })} placeholder="citizen-kyc" /></div>
        <div><label className="label">Data class</label><Select className="w-full" value={t.data_class} onChange={v => setT({ ...t, data_class: v })} options={CLASSES} /></div>
        <div><label className="label">Dataset name</label><input className="input" value={t.dataset_name} onChange={e => setT({ ...t, dataset_name: e.target.value })} placeholder="Citizen KYC records" /></div>
        <div><label className="label">Workload</label><input className="input" value={t.workload_name} onChange={e => setT({ ...t, workload_name: e.target.value })} placeholder="registration-service" /></div>
        <div className="col-span-2"><label className="label">Origin jurisdiction</label>
          <Select className="w-full" value={t.origin_jurisdiction} onChange={v => setT({ ...t, origin_jurisdiction: v })} options={jurOptions.includes(t.origin_jurisdiction) || !t.origin_jurisdiction ? jurOptions : [t.origin_jurisdiction, ...jurOptions]} /></div>
        <div className="col-span-2"><label className="label">Allowed jurisdictions <span className="font-normal text-slate-400">(country, or country:state)</span></label>
          <ListInput value={t.allowed_jurisdictions} onChange={v => setT({ ...t, allowed_jurisdictions: v })} options={jurOptions} /></div>
        <div className="col-span-2"><label className="label">Allowed clouds <span className="font-normal text-slate-400">(empty = any provider the app policy approves)</span></label>
          <ListInput value={t.allowed_clouds} onChange={v => setT({ ...t, allowed_clouds: v })} options={cloudOptions} /></div>
        <div className="col-span-2 grid gap-2 rounded-lg bg-slate-50 p-3">
          {chk('requires_encryption_in_transit', 'Requires encryption in transit', 'Plaintext transfers of this dataset are CRITICAL. Always on for sensitive classes.')}
          {chk('requires_sovereign_kms', 'Requires sovereign key custody', 'Stores must use a customer-managed or HSM key held inside the allowed jurisdictions.')}
        </div>
        <div><label className="label">Owner</label><input className="input" value={t.owner} onChange={e => setT({ ...t, owner: e.target.value })} /></div>
        <div><label className="label">Other labels</label><input className="input mono" value={labels} onChange={e => setLabels(e.target.value)} placeholder="retention=7y" /></div>
        <div className="col-span-2"><label className="label">Description</label><input className="input" value={t.description} onChange={e => setT({ ...t, description: e.target.value })} /></div>
      </div>
    </Modal>
  )
}
