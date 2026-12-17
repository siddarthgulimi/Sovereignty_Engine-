import { useState } from 'react'
import { ShieldCheck, ShieldAlert } from 'lucide-react'
import { api, fmtDate, qs } from '../api'
import type { AuditEntry } from '../types'
import { Button, Card, ErrorBox, PageHeader, Select, Spinner, useLoad } from '../components/ui'

const ACTIONS = ['', 'flag.', 'storage.', 'quota.', 'auth.', 'policy.', 'keys.', 'tags.', 'scenario.', 'transmission.', 'assessment.', 'app.', 'simulation.']

export default function Audit() {
  const [action, setAction] = useState('')
  const { data, error, loading } = useLoad(() => api.get<AuditEntry[]>('/audit' + qs({ action, limit: 400 })), [action])
  const [verify, setVerify] = useState<{ ok: boolean; message: string } | null>(null)
  const check = async () => setVerify(await api.get('/audit/verify'))
  return (
    <div>
      <PageHeader title="Audit trail" subtitle="Tamper-evident record of everything that happened in this workspace. Each entry stores the SHA-256 hash of the entry before it, so any edit breaks the chain."
        actions={<Button variant="primary" onClick={check}><ShieldCheck className="h-4 w-4" />Verify chain</Button>} />
      {verify && (
        <div className={`mb-6 flex items-center gap-2 rounded-lg border px-4 py-3 text-sm ${verify.ok ? 'border-emerald-200 bg-emerald-50 text-emerald-800' : 'border-red-200 bg-red-50 text-red-800'}`}>
          {verify.ok ? <ShieldCheck className="h-4 w-4" /> : <ShieldAlert className="h-4 w-4" />}{verify.message}
        </div>
      )}
      <Card pad={false} actions={<Select value={action} onChange={setAction} options={ACTIONS.map(a => [a, a ? a.replace('.', '') : 'All actions'] as [string, string])} />} title="Entries for this app">
        <ErrorBox error={error} />
        {loading && !data ? <Spinner /> : (
          <div className="overflow-x-auto">
            <table className="tbl"><thead><tr><th>#</th><th>When</th><th>Actor</th><th>Action</th><th>Detail</th><th>Hash</th></tr></thead>
              <tbody>{(data || []).map(e => (
                <tr key={e.seq}><td className="text-xs text-slate-400">{e.seq}</td><td className="whitespace-nowrap text-xs text-slate-500">{fmtDate(e.at)}</td><td className="text-xs">{e.actor}</td>
                  <td className="mono whitespace-nowrap text-xs">{e.action}</td><td className="max-w-xl text-xs text-slate-600">{e.detail}</td><td className="mono text-[10px] text-slate-400" title={e.hash}>{e.hash.slice(0, 12)}…</td></tr>
              ))}</tbody></table>
          </div>
        )}
      </Card>
    </div>
  )
}
