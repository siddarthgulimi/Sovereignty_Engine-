import { useState } from 'react'
import { UserPlus } from 'lucide-react'
import { api, ago, fmtDate } from '../api'
import { useAuth } from '../App'
import type { App, AuditEntry, QuotaStatus, User } from '../types'
import { Badge, Button, Card, ErrorBox, Modal, PageHeader, Select, Spinner, TierBadge, useLoad, useToast } from '../components/ui'
import { UsageBar } from '../components/charts'

type Row = { app: App; score: number; tier: string; tier_label: string; stats: Record<string, number>; quota: QuotaStatus[]; worst_quota_percent: number }

export default function Admin() {
  const { switchApp } = useAuth()
  const toast = useToast()
  const ov = useLoad(() => api.get<Row[]>('/admin/overview'), [])
  const users = useLoad(() => api.get<User[]>('/admin/users'), [])
  const audit = useLoad(() => api.get<AuditEntry[]>('/admin/audit?limit=40'), [])
  const [edit, setEdit] = useState<User | 'new' | null>(null)
  if (!ov.data) return ov.error ? <ErrorBox error={ov.error} /> : <Spinner />
  return (
    <div>
      <PageHeader title="Sovereign team admin" subtitle="Cross-workspace overview for team leads. App teams only ever see their own workspace." />
      <div className="mb-6 grid gap-5 md:grid-cols-2 xl:grid-cols-4">
        {ov.data.map(r => (
          <div key={r.app.app_id} className="card p-5">
            <div className="flex items-center gap-2"><span className="h-2.5 w-2.5 rounded-full" style={{ background: r.app.color }} /><span className="truncate font-semibold">{r.app.app_name}</span></div>
            <div className="mt-0.5 text-xs text-slate-500">{r.app.policy.jurisdiction_name} · {r.app.quota.plan}</div>
            <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1"><span className="text-3xl font-semibold">{r.score.toFixed(1)}</span><TierBadge tier={r.tier} label={r.tier_label} /></div>
            <div className="mt-3 grid grid-cols-3 gap-2 text-center text-xs">
              <div className="rounded-md bg-slate-50 py-1.5"><div className="font-semibold">{r.stats.open_flags ?? 0}</div><div className="text-slate-500">open flags</div></div>
              <div className="rounded-md bg-slate-50 py-1.5"><div className="font-semibold text-red-600">{r.stats.open_critical ?? 0}</div><div className="text-slate-500">critical</div></div>
              <div className="rounded-md bg-slate-50 py-1.5"><div className="font-semibold">{r.stats.assets_insecure ?? 0}/{r.stats.assets ?? 0}</div><div className="text-slate-500">insecure</div></div>
            </div>
            <div className="mt-3 space-y-2">{r.quota.filter(q => ['events_per_month', 'events_per_day'].includes(q.counter)).map(q => <UsageBar key={q.counter} q={q} compact />)}</div>
            <Button size="sm" className="mt-4 w-full" onClick={async () => { await switchApp(r.app.app_id); toast('info', 'Switched to ' + r.app.app_name) }}>Open workspace</Button>
          </div>
        ))}
      </div>
      <div className="grid gap-6 xl:grid-cols-3">
        <Card title="Users & app credentials" className="xl:col-span-2" pad={false} actions={<Button size="sm" variant="primary" onClick={() => setEdit('new')}><UserPlus className="h-3.5 w-3.5" />Add user</Button>}>
          <table className="tbl"><thead><tr><th>User</th><th>Workspace access</th><th>Last sign-in</th><th /></tr></thead>
            <tbody>{(users.data || []).map(u => (
              <tr key={u.username}>
                <td><div className="font-medium">{u.display_name}</div><div className="mono text-[11px] text-slate-400">{u.username}</div></td>
                <td>{u.team_admin ? <Badge className="bg-blue-50 text-blue-700 ring-blue-200">team admin · all apps</Badge> : (
                  <div className="flex flex-wrap gap-1">{u.grants.filter(g => !g.revoked).map(g => <Badge key={g.app_id} className="bg-slate-50 text-slate-600 ring-slate-200">{g.app_id} · {g.role.replace('_', ' ')}</Badge>)}</div>)}</td>
                <td className="text-xs text-slate-500">{u.last_login ? ago(u.last_login) : 'never'}</td>
                <td className="text-right"><Button size="sm" variant="ghost" onClick={() => setEdit(u)}>Edit</Button></td>
              </tr>))}</tbody></table>
        </Card>
        <Card title="Recent activity, all workspaces" pad={false}>
          <ul className="divide-y divide-slate-100">{(audit.data || []).map(e => (
            <li key={e.seq} className="px-4 py-2.5 text-xs"><div className="flex justify-between gap-2"><span className="mono">{e.action}</span><span className="text-slate-400">{fmtDate(e.at)}</span></div>
              <div className="mt-0.5 truncate text-slate-500">{e.app_id || 'global'} · {e.actor} · {e.detail}</div></li>))}</ul>
        </Card>
      </div>
      {edit && <UserModal user={edit === 'new' ? null : edit} apps={ov.data.map(r => r.app)} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); users.reload() }} />}
    </div>
  )
}

function UserModal({ user, apps, onClose, onSaved }: { user: User | null; apps: App[]; onClose: () => void; onSaved: () => void }) {
  const toast = useToast()
  const [username, setUsername] = useState(user?.username || '')
  const [display, setDisplay] = useState(user?.display_name || '')
  const [password, setPassword] = useState('')
  const [admin, setAdmin] = useState(user?.team_admin || false)
  const [grants, setGrants] = useState<Record<string, string>>(Object.fromEntries((user?.grants || []).filter(g => !g.revoked).map(g => [g.app_id, g.role])))
  const save = async () => {
    const g: Record<string, string> = {}
    Object.entries(grants).forEach(([k, v]) => { if (v) g[k] = v })
    try { await api.put('/admin/users', { username, display_name: display, password, team_admin: admin, grants: g }); toast('ok', 'User saved'); onSaved() } catch (e) { toast('err', String((e as Error).message)) }
  }
  return (
    <Modal open onClose={onClose} title={user ? `Edit ${user.username}` : 'Add user'} footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" onClick={save}>Save</Button></>}>
      <div className="space-y-3">
        <div className="grid grid-cols-2 gap-3">
          <div><label className="label">Username</label><input className="input" disabled={!!user} value={username} onChange={e => setUsername(e.target.value)} /></div>
          <div><label className="label">Display name</label><input className="input" value={display} onChange={e => setDisplay(e.target.value)} /></div>
        </div>
        <div><label className="label">{user ? 'New password (leave blank to keep)' : 'Password (8+ characters)'}</label><input className="input" type="password" value={password} onChange={e => setPassword(e.target.value)} /></div>
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={admin} onChange={e => setAdmin(e.target.checked)} />Team admin (all workspaces, quotas, users)</label>
        {!admin && (
          <div><div className="label">App workspace credentials</div>
            <div className="divide-y divide-slate-100 rounded-lg border border-slate-200">{apps.map(a => (
              <div key={a.app_id} className="flex items-center justify-between gap-3 px-3 py-2"><span className="text-sm">{a.app_name}</span>
                <Select value={grants[a.app_id] || ''} onChange={v => setGrants({ ...grants, [a.app_id]: v })} options={[['', 'No access'], ['viewer', 'Viewer'], ['analyst', 'Analyst'], ['app_owner', 'App owner']]} /></div>))}</div>
          </div>
        )}
      </div>
    </Modal>
  )
}
