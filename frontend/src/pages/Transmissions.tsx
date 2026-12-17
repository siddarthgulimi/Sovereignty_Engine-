import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Search, Download, FlaskConical, Lock, Unlock, CheckCircle2, XCircle, Info } from 'lucide-react'
import { api, fmtBytes, fmtDate, fmtNum, qs } from '../api'
import type { Catalog, App, TxResult, AssetView } from '../types'
import { Button, Card, cx, Drawer, Empty, ErrorBox, KV, Modal, PageHeader, Segmented, Select, SeverityBadge, Spinner, useLoad, VerdictBadge, Badge } from '../components/ui'

type Page = { total: number; items: TxResult[]; stats: Record<string, number> }
const CATS = ['', 'JURISDICTION', 'UNAPPROVED_CLOUD', 'THIRD_PARTY', 'TRANSIT_ENCRYPTION', 'TAGGING', 'ROUTING', 'VOLUME']

export default function Transmissions() {
  const [verdict, setVerdict] = useState<'all' | 'FLAGGED,BLOCKED' | 'BLOCKED' | 'COMPLIANT'>('FLAGGED,BLOCKED')
  const [severity, setSeverity] = useState('')
  const [category, setCategory] = useState('')
  const [q, setQ] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [offset, setOffset] = useState(0)
  const [sel, setSel] = useState<string | null>(null)
  const [tryOpen, setTryOpen] = useState(false)
  const limit = 50
  useEffect(() => setOffset(0), [verdict, severity, category, q, from, to])
  const { data, error, loading } = useLoad(() => api.get<Page>('/transmissions' + qs({ verdict: verdict === 'all' ? '' : verdict, severity, category, q, from, to, limit, offset })),
    [verdict, severity, category, q, from, to, offset])

  return (
    <div>
      <PageHeader title="Cross-cloud transmissions & flags"
        subtitle="Every data movement between clouds, regions and endpoints, evaluated against this app's sovereignty policy: jurisdiction, approved clouds, transit encryption, tags and packet routing."
        actions={<>
          <Button onClick={() => setTryOpen(true)}><FlaskConical className="h-4 w-4" />Test a transfer</Button>
          <a href="/api/v1/export?kind=transmissions"><Button><Download className="h-4 w-4" />Export CSV</Button></a>
        </>} />
      <Card pad={false}>
        <div className="flex flex-wrap items-center gap-3 border-b border-slate-100 px-5 py-3">
          <Segmented value={verdict} onChange={setVerdict} options={[['FLAGGED,BLOCKED', `Flagged & blocked`], ['BLOCKED', 'Blocked'], ['COMPLIANT', 'Compliant'], ['all', 'All']]} />
          <Select value={severity} onChange={setSeverity} options={[['', 'Any severity'], 'CRITICAL', 'HIGH', 'MEDIUM', 'LOW']} />
          <Select value={category} onChange={setCategory} options={CATS.map(c => [c, c ? c.replace('_', ' ').toLowerCase() : 'Any category'] as [string, string])} />
          <input type="date" className="input w-auto py-1.5" value={from} onChange={e => setFrom(e.target.value)} title="From" />
          <input type="date" className="input w-auto py-1.5" value={to} onChange={e => setTo(e.target.value)} title="To" />
          <div className="relative ml-auto min-w-[220px] flex-1 sm:flex-none">
            <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-slate-400" />
            <input className="input py-1.5 pl-8" placeholder="Search route, endpoint, tag, id" value={q} onChange={e => setQ(e.target.value)} />
          </div>
        </div>
        {data && <div className="flex flex-wrap gap-4 px-5 pt-3 text-xs text-slate-500">
          <span>In range: <b className="text-ink">{fmtNum(data.stats.all || 0)}</b></span>
          <span>Compliant: <b className="text-emerald-700">{fmtNum(data.stats.COMPLIANT || 0)}</b></span>
          <span>Flagged: <b className="text-amber-700">{fmtNum(data.stats.FLAGGED || 0)}</b></span>
          <span>Blocked: <b className="text-red-700">{fmtNum(data.stats.BLOCKED || 0)}</b></span>
          <span className="ml-auto">Showing {data.total ? offset + 1 : 0}–{Math.min(offset + limit, data.total)} of {fmtNum(data.total)}</span>
        </div>}
        <ErrorBox error={error} />
        {loading && !data ? <Spinner /> : data && data.items.length === 0 ? <Empty title="No transmissions match these filters" /> : data && (
          <div className="overflow-x-auto">
            <table className="tbl mt-2">
              <thead><tr><th>Time</th><th>Verdict</th><th>Route</th><th>Transport</th><th className="text-right">Volume</th><th>ATAG</th><th>Rules fired</th></tr></thead>
              <tbody>
                {data.items.map(t => (
                  <tr key={t.event.event_id} className="cursor-pointer" onClick={() => setSel(t.event.event_id)}>
                    <td className="whitespace-nowrap text-slate-500">{fmtDate(t.event.timestamp)}</td>
                    <td><div className="flex flex-wrap items-center gap-1"><VerdictBadge v={t.verdict} />{t.max_severity !== 'NONE' && <SeverityBadge s={t.max_severity} />}</div></td>
                    <td className="max-w-[360px]">
                      <div className="flex items-center gap-1.5 text-sm"><span className="truncate">{t.event.source.label}</span><ArrowRight className="h-3.5 w-3.5 shrink-0 text-slate-400" /><span className="truncate font-medium">{t.event.destination.label}</span></div>
                      <div className="text-[11px] text-slate-400">{t.event.kind} · {t.event.source.country} → {t.event.destination.country}{t.event.destination.state ? ` (${t.event.destination.state})` : ''}</div>
                    </td>
                    <td className="whitespace-nowrap">
                      <span className={cx('inline-flex items-center gap-1 text-xs', t.event.encrypted ? 'text-slate-600' : 'font-semibold text-red-600')}>
                        {t.event.encrypted ? <Lock className="h-3 w-3" /> : <Unlock className="h-3 w-3" />}{t.event.protocol}:{t.event.port}{t.event.tls_version ? ` · TLS ${t.event.tls_version}` : ''}
                      </span>
                    </td>
                    <td className="whitespace-nowrap text-right tabular-nums">{fmtBytes(t.event.bytes)}</td>
                    <td className="whitespace-nowrap">{t.event.dataset_tag ? <span className="mono text-xs">{t.event.dataset_tag}</span> : <span className="text-xs italic text-amber-700">no ATAG</span>}<div className="text-[11px] text-slate-400">{t.event.data_class}</div></td>
                    <td className="max-w-[240px]"><div className="flex flex-wrap gap-1">{(t.hits || []).map(h => <span key={h.rule_id} className="mono rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">{h.rule_id}</span>)}</div></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {data && data.total > limit && (
          <div className="flex justify-end gap-2 border-t border-slate-100 px-5 py-3">
            <Button size="sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>Previous</Button>
            <Button size="sm" disabled={offset + limit >= data.total} onClick={() => setOffset(offset + limit)}>Next</Button>
          </div>
        )}
      </Card>
      {sel && <TxDrawer id={sel} onClose={() => setSel(null)} />}
      <TryTransfer open={tryOpen} onClose={() => setTryOpen(false)} />
    </div>
  )
}

export function TxDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { data, error } = useLoad(() => api.get<TxResult>('/transmissions/' + id), [id])
  return (
    <Drawer open onClose={onClose} title={<span className="mono">{id}</span>} subtitle={data && fmtDate(data.event.timestamp)}>
      <ErrorBox error={error} />
      {!data ? <Spinner /> : <TxDetail t={data} />}
    </Drawer>
  )
}

export function TxDetail({ t }: { t: TxResult }) {
  const e = t.event
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-2"><VerdictBadge v={t.verdict} />{t.max_severity !== 'NONE' && <SeverityBadge s={t.max_severity} />}
        {e.simulated && <Badge className="bg-slate-50 text-slate-500 ring-slate-200">simulated</Badge>}{t.over_quota && <Badge className="bg-red-50 text-red-700 ring-red-200">over quota</Badge>}</div>
      <div className="grid gap-3 sm:grid-cols-[1fr_auto_1fr] sm:items-center">
        <EndpointCard title="Source" e={e.source} />
        <ArrowRight className="mx-auto h-5 w-5 text-slate-400" />
        <EndpointCard title="Destination" e={e.destination} />
      </div>
      <section>
        <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Packet & transport details</h3>
        <KV rows={[
          ['Kind', e.kind], ['Protocol / port', `${e.protocol} : ${e.port}`],
          ['Encryption in transit', e.encrypted ? `Yes${e.tls_version ? ` · TLS ${e.tls_version}` : ''}${e.cipher ? ` · ${e.cipher}` : ''}` : <span className="font-semibold text-red-600">No (plaintext)</span>],
          ['Volume', `${fmtBytes(e.bytes)} in ${fmtNum(e.packets)} packets`], ['ATAG', e.dataset_tag ? <span><span className="mono">{e.dataset_tag}</span>{e.atag_inherited && <span className="ml-2 rounded bg-blue-50 px-1.5 py-0.5 text-[10px] font-medium text-blue-700">inherited from {e.source_asset}</span>}</span> : <span className="italic text-amber-700">none</span>],
          ['Data class', e.data_class || '—'], ['Reported by', e.reporter],
        ]} />
      </section>
      {e.path && e.path.length > 0 && (
        <section>
          <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Observed network path</h3>
          <div className="flex flex-wrap items-center gap-1.5">
            {e.path.map((h, i) => (
              <span key={i} className="flex items-center gap-1.5">
                <span className={cx('rounded-md px-2 py-1 text-xs ring-1', t.hits.some(x => x.rule_id === 'TX-RTE-001' && x.evidence.foreign_hops?.includes(`(${h.country})`)) ? 'bg-red-50 text-red-700 ring-red-200' : 'bg-slate-50 text-slate-600 ring-slate-200')}>
                  {h.city || h.region || h.asn || 'hop'} <b>{h.country}</b>
                </span>
                {i < e.path!.length - 1 && <ArrowRight className="h-3 w-3 text-slate-300" />}
              </span>
            ))}
          </div>
        </section>
      )}
      <section>
        <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Flags ({t.hits.length})</h3>
        {t.hits.length === 0 ? <p className="text-sm text-emerald-700">No rule fired: this transfer complies with the policy.</p> : (
          <div className="space-y-3">
            {t.hits.map(h => (
              <div key={h.rule_id} className="rounded-lg border border-slate-200 p-4">
                <div className="flex flex-wrap items-center gap-2"><SeverityBadge s={h.severity} /><span className="text-sm font-semibold">{h.title}</span><span className="mono ml-auto text-[11px] text-slate-400">{h.rule_id} · {h.category}</span></div>
                <p className="mt-2 text-sm text-slate-700"><b>Why:</b> {h.reason}</p>
                <p className="mt-1 text-sm text-slate-600"><b>Fix:</b> {h.remediation}</p>
                {Object.keys(h.evidence).length > 0 && <div className="mt-2 flex flex-wrap gap-1.5">{Object.entries(h.evidence).filter(([, v]) => v).map(([k, v]) => <span key={k} className="mono rounded bg-slate-50 px-1.5 py-0.5 text-[10px] text-slate-600 ring-1 ring-slate-200">{k}={v}</span>)}</div>}
              </div>
            ))}
          </div>
        )}
        {t.flag_ids.length > 0 && <p className="mt-2 text-xs text-slate-500">Recorded in flag history: {t.flag_ids.map(f => <Link key={f} className="mono mr-2 text-blue-600" to={`/flags?open=${f}`}>{f}</Link>)}</p>}
      </section>
      {t.trace && (
        <section>
          <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Engine evaluation trace</h3>
          <ol className="space-y-1">
            {t.trace.map((s, i) => (
              <li key={i} className="flex items-start gap-2 text-xs">
                {s.result === 'pass' ? <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-600" /> : s.result === 'fail' ? <XCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-red-600" /> : <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-slate-400" />}
                <span className="w-40 shrink-0 font-medium text-slate-700">{s.check}</span><span className="text-slate-600">{s.detail}</span>
              </li>
            ))}
          </ol>
        </section>
      )}
    </div>
  )
}

function EndpointCard({ title, e }: { title: string; e: TxResult['event']['source'] }) {
  return (
    <div className="rounded-lg border border-slate-200 p-3">
      <div className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">{title}</div>
      <div className="mt-1 text-sm font-medium">{e.label}</div>
      <div className="text-xs text-slate-500">{[e.city, e.state, e.country].filter(Boolean).join(', ')}</div>
      <div className="mono mt-1 text-[11px] text-slate-400">{e.provider}{e.region ? ':' + e.region : ''}{e.endpoint ? ' ' + e.endpoint : ''}</div>
    </div>
  )
}

function TryTransfer({ open, onClose }: { open: boolean; onClose: () => void }) {
  const cat = useLoad(() => api.get<Catalog>('/catalog'), [])
  const app = useLoad(() => api.get<{ app: App }>('/app'), [])
  const assets = useLoad(() => api.get<AssetView[]>('/storage'), [])
  const [f, setF] = useState({ src: 'aws:ap-south-1', dst: 'aws:us-east-1', external: '', protocol: 'HTTPS', port: 443, encrypted: true, tls: '1.3', tag: '', mb: 250, hop: '', asset: '' })
  const [res, setRes] = useState<TxResult | null>(null)
  const [busy, setBusy] = useState(false)
  const regions = useMemo(() => (cat.data?.regions || []).map(r => [`${r.provider}:${r.code}`, `${r.provider}:${r.code} · ${r.city} (${r.country})`] as [string, string]), [cat.data])
  useEffect(() => { if (app.data?.app.tags[0] && !f.tag) setF(x => ({ ...x, tag: app.data!.app.tags[0].tag })) }, [app.data]) // eslint-disable-line
  const run = async () => {
    setBusy(true)
    const [sp, sr] = f.src.split(':'), [dp, dr] = f.dst.split(':')
    try {
      setRes(await api.post<TxResult>('/evaluate', {
        kind: 'api_call', source: { provider: sp, region: sr }, destination: f.external ? { provider: 'external', endpoint: f.external } : { provider: dp, region: dr },
        protocol: f.protocol, port: Number(f.port), encrypted: f.encrypted, tls_version: f.encrypted ? f.tls : '', bytes: Math.round(f.mb * 1048576), dataset_tag: f.asset ? '' : f.tag, source_asset: f.asset || undefined,
        path: f.hop ? [{ country: f.hop, city: 'transit' }] : undefined,
      }))
    } finally { setBusy(false) }
  }
  return (
    <Modal open={open} onClose={() => { onClose(); setRes(null) }} title="Test a transfer (dry run)" footer={<><Button onClick={onClose}>Close</Button><Button variant="primary" busy={busy} onClick={run}>Evaluate</Button></>}>
      <p className="mb-4 text-xs text-slate-500">Evaluates a hypothetical transfer against this app's policy. Nothing is recorded and no quota is used.</p>
      <div className="grid grid-cols-2 gap-3">
        <div className="col-span-2"><label className="label">Source region</label><Select className="w-full" value={f.src} onChange={v => setF({ ...f, src: v })} options={regions} /></div>
        <div className="col-span-2"><label className="label">Destination region</label><Select className="w-full" value={f.dst} onChange={v => setF({ ...f, dst: v })} options={regions} /></div>
        <div className="col-span-2"><label className="label">…or external endpoint host</label><input className="input" placeholder="e.g. api.trackly-analytics.io" value={f.external} onChange={e => setF({ ...f, external: e.target.value })} /></div>
        <div><label className="label">Protocol</label><Select className="w-full" value={f.protocol} onChange={v => setF({ ...f, protocol: v, port: ({ HTTPS: 443, HTTP: 80, FTP: 21, SFTP: 22, PostgreSQL: 5432 } as Record<string, number>)[v] || f.port, encrypted: !['HTTP', 'FTP'].includes(v) })} options={['HTTPS', 'HTTP', 'SFTP', 'FTP', 'PostgreSQL', 'gRPC']} /></div>
        <div><label className="label">TLS</label><Select className="w-full" value={f.encrypted ? f.tls : 'none'} onChange={v => setF({ ...f, encrypted: v !== 'none', tls: v === 'none' ? '' : v })} options={['1.3', '1.2', '1.1', '1.0', 'none']} /></div>
        <div><label className="label">ATAG</label><Select className="w-full" value={f.tag} disabled={!!f.asset} onChange={v => setF({ ...f, tag: v })} options={[['', '(untagged)'], ...(app.data?.app.tags || []).map(t => [t.tag, `${t.tag} · ${t.data_class}`] as [string, string])]} /></div>
        <div><label className="label">Volume (MB)</label><input className="input" type="number" value={f.mb} onChange={e => setF({ ...f, mb: Number(e.target.value) })} /></div>
        <div className="col-span-2"><label className="label">…or inherit the ATAG from a source store</label><Select className="w-full" value={f.asset} onChange={v => setF({ ...f, asset: v })} options={[['', '(no source store)'], ...(assets.data || []).map(a => [a.asset.asset_id, `${a.asset.name} · ${a.asset.dataset_tag || 'no ATAG'}`] as [string, string])]} /></div>
        <div className="col-span-2"><label className="label">Transit hop country (optional)</label><input className="input" placeholder="e.g. SG" value={f.hop} onChange={e => setF({ ...f, hop: e.target.value.toUpperCase() })} /></div>
      </div>
      {res && <div className="mt-5 border-t border-slate-200 pt-4"><TxDetail t={res} /></div>}
    </Modal>
  )
}
