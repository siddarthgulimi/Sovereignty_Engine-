import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ShieldCheck, Lock, ArrowRight, Plus } from 'lucide-react'
import { api, setCsrf } from '../api'
import { useAuth } from '../App'
import type { AppRef, Me } from '../types'
import { Button, cx, ErrorBox, Modal, Select, TierBadge, useToast } from '../components/ui'
import { UsageBar } from '../components/charts'

type Demo = { username: string; password: string; display: string; access: string[] }
const ROLE: Record<string, string> = { team_admin: 'Team admin', app_owner: 'App owner', analyst: 'Analyst', viewer: 'Viewer' }

export default function Login({ selectOnly }: { selectOnly?: boolean }) {
  const { me, setMe, switchApp, logout } = useAuth()
  const nav = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [err, setErr] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [demo, setDemo] = useState<Demo[]>([])
  const [pending, setPending] = useState<Me | null>(selectOnly ? me : null)

  useEffect(() => { api.get<Demo[]>('/auth/demo-users').then(setDemo).catch(() => {}) }, [])
  useEffect(() => { if (selectOnly) setPending(me) }, [selectOnly, me])

  const submit = async (e?: React.FormEvent) => {
    e?.preventDefault()
    setBusy(true); setErr(null)
    try {
      const m = await api.post<Me>('/auth/login', { username, password })
      setCsrf(m.csrf)
      setPending(m)
    } catch (x) { setErr(x) } finally { setBusy(false) }
  }

  const enter = async (a: AppRef) => {
    try {
      await switchApp(a.app_id)
      if (!selectOnly) setMe(await api.get<Me>('/auth/me'))
      nav('/')
    } catch (x) { setErr(x) }
  }

  return (
    <div className="flex min-h-screen bg-slate-50">
      <div className="relative hidden w-[42%] flex-col justify-between overflow-hidden bg-gradient-to-br from-blue-700 via-blue-600 to-indigo-700 p-12 text-white xl:flex">
        <div className="flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/15 ring-1 ring-white/25"><ShieldCheck className="h-6 w-6" /></div>
          <div><div className="text-lg font-semibold">Sovereignty Engine Suite</div><div className="text-sm text-blue-100">For the Sovereign Team</div></div>
        </div>
        <div>
          <h1 className="text-4xl font-semibold leading-tight tracking-tight">Know where your data lives,<br />where it travels, and prove it.</h1>
          <p className="mt-4 max-w-md text-blue-100">The engine runs inside this application on your own machine. Every app has its own credentials, workspace and usage limits.</p>
          <ol className="mt-10 max-w-md space-y-2.5 text-sm">
            {FLOW.map(([t, d], i) => (
              <li key={i} className="flex items-start gap-3 rounded-lg bg-white/10 p-3 ring-1 ring-white/15">
                <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-white/20 text-xs font-semibold">{i + 1}</span>
                <span><span className="block font-medium">{t}</span><span className="block text-xs text-blue-100">{d}</span></span>
              </li>
            ))}
          </ol>
        </div>
        <div className="text-xs text-blue-200">All data stays on this computer · loopback only by default</div>
      </div>

      <div className="flex flex-1 items-center justify-center p-6">
        {!pending ? (
          <div className="w-full max-w-md">
            <div className="mb-8 xl:hidden"><div className="flex items-center gap-2 text-lg font-semibold"><ShieldCheck className="h-6 w-6 text-blue-600" />Sovereignty Engine Suite</div></div>
            <h2 className="text-2xl font-semibold tracking-tight">Sign in</h2>
            <p className="mt-1 text-sm text-slate-500">Use your Sovereign Team credentials. You will choose an app workspace next.</p>
            <form onSubmit={submit} className="mt-6 space-y-4">
              <ErrorBox error={err} />
              <div><label className="label" htmlFor="u">Username</label><input id="u" className="input" autoComplete="username" value={username} onChange={e => setUsername(e.target.value)} autoFocus /></div>
              <div><label className="label" htmlFor="p">Password</label><input id="p" className="input" type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} /></div>
              <Button type="submit" variant="primary" busy={busy} className="w-full py-2.5" disabled={!username || !password}><Lock className="h-4 w-4" />Sign in</Button>
            </form>
            {demo.length > 0 && (
              <div className="mt-8 rounded-xl border border-slate-200 bg-white p-4">
                <div className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Demo credentials · click to fill</div>
                <div className="divide-y divide-slate-100">
                  {demo.map(d => (
                    <button key={d.username} onClick={() => { setUsername(d.username); setPassword(d.password) }} className="flex w-full items-center justify-between gap-3 py-2 text-left hover:bg-slate-50">
                      <span><span className="block text-sm font-medium">{d.username}</span><span className="block text-[11px] text-slate-500">{d.access.join(', ')}</span></span>
                      <span className="mono text-xs text-slate-400">{d.password}</span>
                    </button>
                  ))}
                </div>
                <p className="mt-2 text-[11px] text-slate-400">Change these passwords before sharing the machine (user menu → Change password).</p>
              </div>
            )}
          </div>
        ) : (
          <Selector me={pending} onEnter={enter} onBack={async () => { if (selectOnly) nav('/'); else { await logout(); setPending(null) } }} selectOnly={!!selectOnly} err={err} />
        )}
      </div>
    </div>
  )
}

const FLOW: [string, string][] = [
  ['Open an app workspace', 'Each app has its own credentials, API keys and usage quota.'],
  ['Set the policy and ATAGs', 'Where data may live and travel, per app and per dataset.'],
  ['Send server-side telemetry', 'Transfers and storage inventory via the API, or the Scenario lab.'],
  ['Review verdicts and flags', 'SECURE / INSECURE stores, flagged transfers, Degree of Sovereignty.'],
  ['Fix, rescan and prove it', 'Flag history shows before/after; the audit chain proves it.'],
]

function Selector({ me, onEnter, onBack, selectOnly, err }: { me: Me; onEnter: (a: AppRef) => void; onBack: () => void; selectOnly: boolean; err: unknown }) {
  const [create, setCreate] = useState(false)
  const canProvision = me.user.team_admin || me.apps.some(a => a.role === 'app_owner')
  return (
    <div className="w-full max-w-4xl">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">Choose an app workspace</h2>
          <p className="mt-1 text-sm text-slate-500">Signed in as <b>{me.user.display_name}</b>. Each workspace is isolated: its data, keys, flags and quotas are only visible inside it.</p>
        </div>
        <div className="flex gap-2">
          {canProvision && <Button onClick={() => setCreate(true)}><Plus className="h-4 w-4" />Provision app</Button>}
          <Button variant="ghost" onClick={onBack}>{selectOnly ? 'Back' : 'Sign out'}</Button>
        </div>
      </div>
      <ErrorBox error={err} />
      <div className="grid gap-4 md:grid-cols-2">
        {me.apps.map(a => (
          <button key={a.app_id} onClick={() => onEnter(a)} className={cx('card group p-5 text-left transition hover:border-blue-300 hover:shadow-md', a.app_id === me.active_app && selectOnly && 'ring-2 ring-blue-200')}>
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <span className="h-3 w-3 rounded-full" style={{ background: a.color }} />
                <div><div className="font-semibold">{a.app_name}</div><div className="text-xs text-slate-500">{a.app_id} · {a.jurisdiction} · {a.environment}</div></div>
              </div>
              <ArrowRight className="h-4 w-4 text-slate-300 transition group-hover:translate-x-0.5 group-hover:text-blue-600" />
            </div>
            <div className="mt-4 flex items-center gap-3">
              <span className="text-2xl font-semibold">{a.score.toFixed(1)}</span>
              <TierBadge tier={a.tier} label={({ S1: 'Fully', S2: 'Substantial', S3: 'Partial', S4: 'Limited', S5: 'Non-sovereign' } as Record<string, string>)[a.tier]} />
              <span className="ml-auto rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600">{ROLE[a.role]}</span>
            </div>
            <div className="mt-4 space-y-2.5">
              {a.quota.filter(q => ['events_per_month', 'events_per_day', 'scan_runs_per_day'].includes(q.counter)).map(q => <UsageBar key={q.counter} q={q} compact />)}
            </div>
            <div className="mt-3 text-[11px] text-slate-400">Plan: {a.plan}</div>
          </button>
        ))}
      </div>
      <div className="mt-8 rounded-xl border border-slate-200 bg-white p-5">
        <div className="mb-3 text-xs font-semibold uppercase tracking-wide text-slate-500">How it works, start to finish</div>
        <ol className="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-5">
          {FLOW.map(([t, d], i) => (
            <li key={i}><span className="mb-1 flex h-6 w-6 items-center justify-center rounded-full bg-blue-50 text-xs font-semibold text-blue-700">{i + 1}</span><span className="block font-medium">{t}</span><span className="block text-xs text-slate-500">{d}</span></li>
          ))}
        </ol>
      </div>
      <CreateApp open={create} onClose={() => setCreate(false)} admin={me.user.team_admin} />
    </div>
  )
}

function CreateApp({ open, onClose, admin }: { open: boolean; onClose: () => void; admin: boolean }) {
  const { refresh, switchApp } = useAuth()
  const toast = useToast()
  const nav = useNavigate()
  const [f, setF] = useState({ app_name: '', app_id: '', description: '', team: '', environment: 'production', app_type: 'web', jurisdiction: 'IN', plan: 'Starter', color: '#0ea5e9' })
  const [busy, setBusy] = useState(false)
  const [key, setKey] = useState('')
  const set = (k: string) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => setF({ ...f, [k]: e.target.value })
  const save = async () => {
    setBusy(true)
    try {
      const r = await api.post<{ app: { app_id: string }; ingest_key: string }>('/apps', f)
      await refresh()
      setKey(r.ingest_key)
      await switchApp(r.app.app_id)
      toast('ok', `Workspace ${f.app_name} provisioned`)
    } catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  return (
    <Modal open={open} onClose={onClose} title={key ? 'Workspace ready' : 'Provision a new app workspace'}
      footer={key ? <Button variant="primary" onClick={() => { onClose(); nav('/settings?tab=keys') }}>Open app settings</Button>
        : <><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save} disabled={!f.app_name}>Provision</Button></>}>
      {key ? (
        <div className="space-y-3 text-sm">
          <p>The workspace has its own policy, quota and an ingest key for your telemetry connector. Copy the key now; it is stored only as a hash.</p>
          <div className="mono break-all rounded-lg bg-slate-100 p-3 text-xs">{key}</div>
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-4">
          <div className="col-span-2"><label className="label">App name</label><input className="input" value={f.app_name} onChange={set('app_name')} placeholder="e.g. TaxPortal-Prod" /></div>
          <div><label className="label">App id (optional)</label><input className="input" value={f.app_id} onChange={set('app_id')} placeholder="taxportal-prod" /></div>
          <div><label className="label">Team</label><input className="input" value={f.team} onChange={set('team')} /></div>
          <div className="col-span-2"><label className="label">Description</label><textarea className="input" rows={2} value={f.description} onChange={set('description')} /></div>
          <div><label className="label">Jurisdiction</label><Select className="w-full" value={f.jurisdiction} onChange={v => setF({ ...f, jurisdiction: v })} options={[['IN', 'India'], ['EU', 'European Union'], ['US', 'United States'], ['SG', 'Singapore'], ['AE', 'UAE']]} /></div>
          <div><label className="label">Environment</label><Select className="w-full" value={f.environment} onChange={v => setF({ ...f, environment: v })} options={['production', 'staging', 'sandbox']} /></div>
          <div><label className="label">App type</label><Select className="w-full" value={f.app_type} onChange={v => setF({ ...f, app_type: v })} options={['web', 'mobile', 'standalone', 'api', 'batch']} /></div>
          <div><label className="label">Plan {admin ? '' : '(owners: Starter)'}</label><Select className="w-full" value={f.plan} onChange={v => setF({ ...f, plan: v })} options={admin ? ['Sandbox', 'Starter', 'Standard', 'Enterprise'] : ['Starter']} /></div>
          <div><label className="label">Colour</label><input type="color" className="h-9 w-16 rounded border border-slate-300" value={f.color} onChange={set('color')} /></div>
        </div>
      )}
    </Modal>
  )
}
