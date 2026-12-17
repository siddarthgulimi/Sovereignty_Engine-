import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { ScanLine, Wrench, CheckCircle2, XCircle, AlertTriangle, Plus, Trash2, MapPin } from 'lucide-react'
import { api, ago, fmtDate } from '../api'
import type { AssetView, StorageAsset, StorageAudit, Flag, ScanRun, App, Catalog, CheckResult } from '../types'
import { Button, Card, cx, Drawer, Empty, ErrorBox, Modal, PageHeader, Segmented, Select, SeverityBadge, Spinner, Stat, StatusBadge, useLoad, useToast, VerdictBadge } from '../components/ui'

const CAT_LABEL: Record<string, string> = { RESIDENCY: 'Jurisdiction & residency', KEY_CUSTODY: 'Encryption at rest & key custody', PUBLIC_ACCESS: 'Public access', IAM: 'IAM exposure', TRANSIT: 'Transit encryption enforcement', LOGGING: 'Audit logging & protection', TAGGING: 'ATAG assignment', ATAG: 'ATAG: jurisdictions, clouds & key custody' }
const KIND: Record<string, string> = { object_bucket: 'Object bucket', database: 'Database', block_volume: 'Block volume', file_share: 'File share', backup_vault: 'Backup vault', snapshot: 'Snapshot', cache: 'Cache / in-memory' }

export default function Storage() {
  const toast = useToast()
  const { data, error, loading, reload } = useLoad(() => api.get<AssetView[]>('/storage'), [])
  const runs = useLoad(() => api.get<ScanRun[]>('/storage/runs'), [])
  const app = useLoad(() => api.get<{ app: App; can: Record<string, boolean> }>('/app'), [])
  const [filter, setFilter] = useState<'all' | 'INSECURE' | 'SECURE'>('all')
  const [params] = useSearchParams()
  const [sel, setSel] = useState<string | null>(params.get('asset'))
  const [busy, setBusy] = useState(false)
  const [add, setAdd] = useState(false)
  const can = app.data?.can || {}

  const scan = async () => {
    setBusy(true)
    try {
      const r = await api.post<{ run: ScanRun }>('/storage/scan')
      toast('ok', `Scan ${r.run.id}: ${r.run.secure} SECURE, ${r.run.insecure} INSECURE · ${r.run.flags_opened} flags opened, ${r.run.flags_resolved} resolved`)
      reload(); runs.reload()
    } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }

  const list = (data || []).filter(v => filter === 'all' || v.audit?.verdict === filter)
  const secure = (data || []).filter(v => v.audit?.verdict === 'SECURE').length
  const insecure = (data || []).filter(v => v.audit?.verdict === 'INSECURE').length
  const avg = data && data.length ? Math.round(data.reduce((s, v) => s + (v.audit?.posture_score ?? 0), 0) / data.length) : 0

  return (
    <div>
      <PageHeader title="Cloud storage security inspector"
        subtitle="How this app's clouds store information: residency of primaries, replicas, backups, compute and caches; encryption and key custody; public and IAM exposure; transport enforcement; logging. Each store gets a SECURE or INSECURE verdict."
        actions={<>
          {can.configure && <Button onClick={() => setAdd(true)}><Plus className="h-4 w-4" />Register asset</Button>}
          {can.scan && <Button variant="primary" busy={busy} onClick={scan}><ScanLine className="h-4 w-4" />Scan all now</Button>}
        </>} />
      <div className="mb-6 grid grid-cols-2 gap-5 lg:grid-cols-4">
        <Stat label="Secure" value={secure} tone="good" />
        <Stat label="Insecure" value={insecure} tone={insecure ? 'bad' : 'good'} />
        <Stat label="Average posture" value={avg} hint="0–100 per store" tone={avg >= 80 ? 'good' : avg >= 60 ? 'warn' : 'bad'} />
        <Stat label="Last scan" value={<span className="text-xl">{runs.data?.[0] ? ago(runs.data[0].at) : '—'}</span>} hint={runs.data?.[0] ? `by ${runs.data[0].by}` : ''} />
      </div>
      <ErrorBox error={error} />
      <Card pad={false} title="Monitored stores" actions={<Segmented value={filter} onChange={setFilter} options={[['all', 'All'], ['INSECURE', 'Insecure'], ['SECURE', 'Secure']]} />}>
        {loading && !data ? <Spinner /> : list.length === 0 ? <Empty title="No stores" /> : (
          <div className="overflow-x-auto">
            <table className="tbl">
              <thead><tr><th>Store</th><th>Location</th><th>Data</th><th>Verdict</th><th>Posture</th><th>Findings</th><th>Open flags</th><th>Scanned</th></tr></thead>
              <tbody>
                {list.map(v => (
                  <tr key={v.asset.asset_id} className="cursor-pointer" onClick={() => setSel(v.asset.asset_id)}>
                    <td><div className="font-medium">{v.asset.name}</div><div className="text-[11px] text-slate-400">{KIND[v.asset.kind] || v.asset.kind} · {v.asset.size_gb.toLocaleString()} GB</div></td>
                    <td className="whitespace-nowrap"><span className="mono text-xs">{v.asset.provider}:{v.asset.region}</span><div className="text-[11px] text-slate-400">{v.asset.replica_regions.length} replica · {v.asset.backup_regions.length} backup</div></td>
                    <td><span className="text-xs font-medium">{v.asset.data_class}</span><div className="mono text-[11px] text-slate-400">{v.asset.dataset_tag || 'no ATAG'}</div></td>
                    <td>{v.audit ? <div className="flex flex-col items-start gap-1"><VerdictBadge v={v.audit.verdict} />{v.audit.severity !== 'NONE' && <SeverityBadge s={v.audit.severity} />}</div> : '—'}</td>
                    <td className="w-40">{v.audit && <div className="flex items-center gap-2"><div className="h-2 flex-1 overflow-hidden rounded-full bg-slate-100"><div className="h-full rounded-full" style={{ width: `${v.audit.posture_score}%`, background: v.audit.posture_score >= 80 ? '#059669' : v.audit.posture_score >= 55 ? '#d97706' : '#dc2626' }} /></div><span className="w-7 text-right text-xs font-semibold">{v.audit.posture_score}</span></div>}</td>
                    <td className="whitespace-nowrap text-xs">{v.audit && <><span className={v.audit.failed ? 'font-semibold text-red-600' : 'text-slate-400'}>{v.audit.failed} failed</span> · <span className={v.audit.warnings ? 'text-amber-700' : 'text-slate-400'}>{v.audit.warnings} warn</span></>}</td>
                    <td className="text-center">{v.open_flags || <span className="text-slate-300">0</span>}</td>
                    <td className="whitespace-nowrap text-xs text-slate-500">{v.audit ? ago(v.audit.scanned_at) : 'never'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      {runs.data && runs.data.length > 0 && (
        <Card title="Recent scan runs" className="mt-6" pad={false}>
          <table className="tbl"><thead><tr><th>Run</th><th>When</th><th>By</th><th>Stores</th><th>Secure</th><th>Insecure</th><th>Flags opened</th><th>Auto-resolved</th></tr></thead>
            <tbody>{runs.data.slice(0, 8).map(r => <tr key={r.id}><td className="mono text-xs">{r.id}</td><td className="text-xs">{fmtDate(r.at)}</td><td className="text-xs">{r.by}</td><td>{r.assets}</td><td className="text-emerald-700">{r.secure}</td><td className="text-red-700">{r.insecure}</td><td>{r.flags_opened}</td><td>{r.flags_resolved}</td></tr>)}</tbody>
          </table>
        </Card>
      )}
      {sel && <AssetDrawer id={sel} canScan={!!can.scan} canConfigure={!!can.configure} onClose={() => setSel(null)} onChange={() => { reload(); runs.reload() }} />}
      {add && app.data && <AddAsset app={app.data.app} onClose={() => setAdd(false)} onDone={() => { setAdd(false); reload() }} />}
    </div>
  )
}

function AssetDrawer({ id, onClose, onChange, canScan, canConfigure }: { id: string; onClose: () => void; onChange: () => void; canScan: boolean; canConfigure: boolean }) {
  const toast = useToast()
  const { data, error, reload } = useLoad(() => api.get<{ asset: StorageAsset; audits: StorageAudit[]; flags: Flag[] }>('/storage/' + id), [id])
  const [busy, setBusy] = useState('')
  const audit = data?.audits[0]
  const groups = useMemo(() => {
    const g: Record<string, CheckResult[]> = {}
    audit?.checks.forEach(c => { (g[c.category] = g[c.category] || []).push(c) })
    return g
  }, [audit])
  const fix = async (checks: string[]) => {
    setBusy(checks.join(',') || 'all')
    try {
      const r = await api.post<{ applied: string[]; quota_error?: { message: string } }>(`/storage/${id}/remediate`, { checks })
      if (r.quota_error) toast('err', 'Fix applied but the rescan was rejected: ' + r.quota_error.message)
      else toast('ok', `Applied ${r.applied.length} fix(es) and rescanned`)
      reload(); onChange()
    } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy('') }
  }
  const rescan = async () => {
    setBusy('scan')
    try { await api.post('/storage/scan', { asset_ids: [id] }); toast('ok', 'Rescanned'); reload(); onChange() }
    catch (e) { toast('err', String((e as Error).message)) } finally { setBusy('') }
  }
  const remove = async () => {
    if (!confirm('Stop monitoring this store? Its open flags will be closed.')) return
    try { await api.del('/storage/' + id); toast('ok', 'Store removed from monitoring'); onChange(); onClose() } catch (e) { toast('err', String((e as Error).message)) }
  }
  const a = data?.asset
  return (
    <Drawer open onClose={onClose} width="max-w-3xl" title={a?.name || id} subtitle={a && `${KIND[a.kind] || a.kind} · ${a.provider}:${a.region} · ${a.data_class}`}>
      <ErrorBox error={error} />
      {!data || !a ? <Spinner /> : (
        <div className="space-y-6">
          <div className="flex flex-wrap items-center gap-3">
            {audit && <><VerdictBadge v={audit.verdict} />{audit.severity !== 'NONE' && <SeverityBadge s={audit.severity} />}<span className="text-sm">Posture <b>{audit.posture_score}</b>/100</span><span className="text-xs text-slate-400">scanned {ago(audit.scanned_at)}</span></>}
            <div className="ml-auto flex gap-2">
              {canScan && <Button size="sm" busy={busy === 'scan'} onClick={rescan}><ScanLine className="h-3.5 w-3.5" />Rescan</Button>}
              {canScan && audit && audit.verdict === 'INSECURE' && <Button size="sm" variant="success" busy={busy === 'all'} onClick={() => fix([])}><Wrench className="h-3.5 w-3.5" />Apply all fixes</Button>}
              {canConfigure && <Button size="sm" variant="danger" onClick={remove}><Trash2 className="h-3.5 w-3.5" /></Button>}
            </div>
          </div>

          <section>
            <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Where this data physically lives</h3>
            <div className="grid gap-2 sm:grid-cols-2">
              <Place label="Primary copy" keys={[`${a.provider}:${a.region}`]} checks={audit?.checks} id="ST-RES-001" />
              <Place label="Replicas" keys={a.replica_regions} checks={audit?.checks} id="ST-RES-002" />
              <Place label="Backups / snapshots" keys={a.backup_regions} checks={audit?.checks} id="ST-RES-003" />
              <Place label="Attached compute" keys={a.compute_region ? [a.compute_region] : []} checks={audit?.checks} id="ST-RES-004" />
              <Place label="Cache / memory" keys={a.memory_region ? [a.memory_region] : []} checks={audit?.checks} id="ST-RES-005" />
              <Place label="Encryption key" keys={a.encryption.key_location ? [a.encryption.key_location] : []} checks={audit?.checks} id="ST-ENC-002" extra={`${a.encryption.key_type}${a.encryption.key_custodian ? ' · ' + a.encryption.key_custodian : ''}`} />
            </div>
          </section>

          {audit && Object.entries(groups).map(([cat, checks]) => (
            <section key={cat}>
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">{CAT_LABEL[cat] || cat}</h3>
              <div className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                {checks.map(c => (
                  <div key={c.check_id} className="flex items-start gap-3 p-3">
                    {c.status === 'pass' ? <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" /> : c.status === 'fail' ? <XCircle className="mt-0.5 h-4 w-4 shrink-0 text-red-600" /> : <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />}
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2"><span className="text-sm font-medium">{c.title}</span>{c.status !== 'pass' && <SeverityBadge s={c.severity} />}<span className="mono ml-auto text-[10px] text-slate-400">{c.check_id}</span></div>
                      <p className="mt-0.5 text-xs text-slate-600">{c.detail}</p>
                      {c.remediation && <p className="mt-1 text-xs text-slate-500"><b>Remediation:</b> {c.remediation}</p>}
                    </div>
                    {c.status !== 'pass' && canScan && c.check_id !== 'ST-TAG-001' && <Button size="sm" busy={busy === c.check_id} onClick={() => fix([c.check_id])}>Fix</Button>}
                  </div>
                ))}
              </div>
            </section>
          ))}

          {data.flags.length > 0 && (
            <section>
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Flag history for this store</h3>
              <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                {data.flags.map(f => (
                  <li key={f.flag_id}><Link to={`/flags?open=${f.flag_id}`} className="flex items-center gap-2 p-3 text-sm hover:bg-slate-50"><StatusBadge s={f.status} /><SeverityBadge s={f.severity} /><span className="truncate">{f.title}</span><span className="ml-auto whitespace-nowrap text-xs text-slate-400">{f.occurrences} scans · {ago(f.last_seen)}</span></Link></li>
                ))}
              </ul>
            </section>
          )}

          <section>
            <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Scan history</h3>
            <div className="flex items-end gap-1" style={{ height: 60 }}>
              {[...data.audits].reverse().map(au => (
                <div key={au.audit_id} title={`${fmtDate(au.scanned_at)}: ${au.verdict} ${au.posture_score}`} className="flex-1 rounded-t" style={{ height: `${Math.max(6, au.posture_score)}%`, background: au.verdict === 'SECURE' ? '#6ee7b7' : '#fca5a5' }} />
              ))}
            </div>
            <div className="mt-1 text-[11px] text-slate-400">Last {data.audits.length} scans (green = SECURE, red = INSECURE; height = posture)</div>
          </section>
        </div>
      )}
    </Drawer>
  )
}

function Place({ label, keys, checks, id, extra }: { label: string; keys: string[]; checks?: CheckResult[]; id: string; extra?: string }) {
  const c = checks?.find(x => x.check_id === id)
  const bad = c && c.status !== 'pass'
  return (
    <div className={cx('rounded-lg border p-3', bad ? 'border-red-200 bg-red-50/50' : 'border-slate-200')}>
      <div className="flex items-center justify-between"><span className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">{label}</span>{c && (bad ? <XCircle className="h-4 w-4 text-red-600" /> : <CheckCircle2 className="h-4 w-4 text-emerald-600" />)}</div>
      {keys.length === 0 ? <div className="mt-1 text-xs text-slate-400">none</div> : keys.map(k => <div key={k} className="mono mt-1 flex items-center gap-1 text-xs"><MapPin className="h-3 w-3 text-slate-400" />{k}</div>)}
      {extra && <div className="mt-1 text-[11px] text-slate-500">{extra}</div>}
    </div>
  )
}

function AddAsset({ app, onClose, onDone }: { app: App; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const cat = useLoad(() => api.get<Catalog>('/catalog'), [])
  const regions = (cat.data?.regions || []).map(r => [`${r.provider}:${r.code}`, `${r.provider}:${r.code} · ${r.city} (${r.country})`] as [string, string])
  const [f, setF] = useState({ name: '', kind: 'object_bucket', region: 'aws:ap-south-1', replica: '', backup: '', tag: app.tags[0]?.tag || '', size_gb: 100, key_type: 'customer_managed', public_read: false, tls: true, audit_log: true, versioning: true })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    const [prov, reg] = f.region.split(':')
    const tag = app.tags.find(t => t.tag === f.tag)
    try {
      const a = await api.put<StorageAsset>('/storage', {
        name: f.name, kind: f.kind, provider: prov, region: reg, replica_regions: f.replica ? [f.replica] : [], backup_regions: f.backup ? [f.backup] : [],
        compute_region: f.region, data_class: tag?.data_class || 'INTERNAL', dataset_tag: f.tag, size_gb: Number(f.size_gb),
        encryption: { at_rest: f.key_type !== 'none', key_type: f.key_type, key_location: f.region, algorithm: 'AES-256-GCM' },
        access: { public_read: f.public_read, public_write: false, wildcard_principals: 0, admin_principals: 3, mfa_delete: false },
        transit: { tls_enforced: f.tls, min_tls: '1.2' }, protection: { audit_log: f.audit_log, access_log: f.audit_log, versioning: f.versioning, deletion_protection: false, retention_days: 90 },
        source: 'manual',
      })
      await api.post('/storage/scan', { asset_ids: [a.asset_id] })
      toast('ok', `${a.name} registered and scanned`)
      onDone()
    } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  return (
    <Modal open onClose={onClose} title="Register a storage asset" footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} disabled={!f.name} onClick={save}>Register & scan</Button></>}>
      <p className="mb-4 text-xs text-slate-500">Normally a read-only connector reports metadata through <span className="mono">PUT /api/v1/storage</span>. Registering uses one monitored-asset slot and one scan run.</p>
      <div className="grid grid-cols-2 gap-3">
        <div className="col-span-2"><label className="label">Name</label><input className="input" value={f.name} onChange={e => setF({ ...f, name: e.target.value })} /></div>
        <div><label className="label">Kind</label><Select className="w-full" value={f.kind} onChange={v => setF({ ...f, kind: v })} options={Object.entries(KIND)} /></div>
        <div><label className="label">Size (GB)</label><input className="input" type="number" value={f.size_gb} onChange={e => setF({ ...f, size_gb: Number(e.target.value) })} /></div>
        <div className="col-span-2"><label className="label">Primary region</label><Select className="w-full" value={f.region} onChange={v => setF({ ...f, region: v })} options={regions} /></div>
        <div><label className="label">Replica region</label><Select className="w-full" value={f.replica} onChange={v => setF({ ...f, replica: v })} options={[['', 'none'], ...regions]} /></div>
        <div><label className="label">Backup region</label><Select className="w-full" value={f.backup} onChange={v => setF({ ...f, backup: v })} options={[['', 'none'], ...regions]} /></div>
        <div><label className="label">ATAG</label><Select className="w-full" value={f.tag} onChange={v => setF({ ...f, tag: v })} options={[['', '(untagged)'], ...app.tags.map(t => [t.tag, `${t.tag} · ${t.data_class}`] as [string, string])]} /></div>
        <div><label className="label">Encryption key</label><Select className="w-full" value={f.key_type} onChange={v => setF({ ...f, key_type: v })} options={[['hsm', 'HSM'], ['customer_managed', 'Customer-managed'], ['provider_managed', 'Provider-managed'], ['none', 'No encryption']]} /></div>
        {([['public_read', 'Public read access'], ['tls', 'TLS enforced'], ['audit_log', 'Audit logging'], ['versioning', 'Versioning']] as [keyof typeof f, string][]).map(([k, l]) => (
          <label key={k} className="flex items-center gap-2 text-sm"><input type="checkbox" checked={Boolean(f[k])} onChange={e => setF({ ...f, [k]: e.target.checked })} />{l}</label>
        ))}
      </div>
    </Modal>
  )
}
