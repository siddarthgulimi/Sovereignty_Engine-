import { useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { LayoutDashboard, ArrowLeftRight, Database, History, FlaskConical, Settings2, ScrollText, Users, ChevronDown, LogOut, KeyRound, Check, ShieldCheck, Tags } from 'lucide-react'
import { useAuth } from '../App'
import { api } from '../api'
import { Button, cx, Modal, useToast } from './ui'
import { UsageBar } from './charts'

const ROLE_LABEL: Record<string, string> = { team_admin: 'Team admin', app_owner: 'App owner', analyst: 'Analyst', viewer: 'Viewer' }

export default function Layout() {
  const { me, switchApp, logout } = useAuth()
  const nav = useNavigate()
  const toast = useToast()
  const [menu, setMenu] = useState<'app' | 'user' | null>(null)
  const [pw, setPw] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const h = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setMenu(null) }
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [])
  if (!me) return null
  const active = me.apps.find(a => a.app_id === me.active_app)
  const worst = active?.quota.filter(q => q.counter !== 'rate_per_minute').sort((a, b) => b.percent - a.percent)[0]

  const items = [
    { to: '/', label: 'Overview', icon: LayoutDashboard, end: true },
    { to: '/atag', label: 'ATAG manager', icon: Tags },
    { to: '/transmissions', label: 'Cross-cloud transmissions', icon: ArrowLeftRight },
    { to: '/storage', label: 'Storage inspector', icon: Database },
    { to: '/flags', label: 'Flag history & analysis', icon: History },
    { to: '/lab', label: 'Scenario lab', icon: FlaskConical },
    { to: '/settings', label: 'App specs, keys & quotas', icon: Settings2 },
    { to: '/audit', label: 'Audit trail', icon: ScrollText },
  ]
  if (me.user.team_admin) items.push({ to: '/admin', label: 'Sovereign team admin', icon: Users })

  return (
    <div className="flex min-h-screen">
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 flex-col border-r border-slate-200 bg-white lg:flex">
        <div className="flex items-center gap-2.5 border-b border-slate-100 px-5 py-4">
          <img src="/favicon.svg" alt="" className="h-8 w-8" />
          <div className="leading-tight"><div className="text-sm font-semibold">Sovereignty Engine</div><div className="text-[11px] text-slate-500">Suite v{me.version}</div></div>
        </div>
        <nav className="flex-1 space-y-0.5 overflow-y-auto p-3">
          {items.map(it => (
            <NavLink key={it.to} to={it.to} end={it.end}
              className={({ isActive }) => cx('flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition',
                isActive ? 'bg-blue-50 text-blue-700' : 'text-slate-600 hover:bg-slate-50 hover:text-ink')}>
              <it.icon className="h-4 w-4 shrink-0" />{it.label}
            </NavLink>
          ))}
        </nav>
        {active && worst && (
          <div className="m-3 rounded-lg border border-slate-200 bg-slate-50 p-3">
            <div className="mb-2 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              <span>Usage · {active.plan}</span><NavLink to="/settings?tab=quota" className="text-blue-600 normal-case">Details</NavLink>
            </div>
            <UsageBar q={worst} compact />
          </div>
        )}
      </aside>

      <div className="flex min-w-0 flex-1 flex-col lg:pl-64">
        <header className="sticky top-0 z-20 flex items-center justify-between gap-3 border-b border-slate-200 bg-white/90 px-4 py-2.5 backdrop-blur lg:px-8" ref={ref}>
          <div className="relative">
            <button onClick={() => setMenu(menu === 'app' ? null : 'app')} className="flex items-center gap-2.5 rounded-lg px-2 py-1.5 hover:bg-slate-50">
              <span className="h-2.5 w-2.5 rounded-full" style={{ background: active?.color }} />
              <span className="text-left leading-tight">
                <span className="block text-sm font-semibold">{active?.app_name}</span>
                <span className="block text-[11px] text-slate-500">{active?.jurisdiction} · {active?.environment} · {ROLE_LABEL[me.role]}</span>
              </span>
              <ChevronDown className="h-4 w-4 text-slate-400" />
            </button>
            {menu === 'app' && (
              <div className="absolute left-0 top-full mt-1 w-80 rounded-xl border border-slate-200 bg-white p-1.5 shadow-xl">
                <div className="px-2.5 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-slate-400">Switch app workspace</div>
                {me.apps.map(a => (
                  <button key={a.app_id} onClick={async () => {
                    setMenu(null)
                    try { await switchApp(a.app_id); toast('info', `Switched to ${a.app_name}`) } catch (e) { toast('err', String((e as Error).message)) }
                  }} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left hover:bg-slate-50">
                    <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: a.color }} />
                    <span className="min-w-0 flex-1"><span className="block truncate text-sm font-medium">{a.app_name}</span><span className="block text-[11px] text-slate-500">{ROLE_LABEL[a.role]} · score {a.score.toFixed(1)} ({a.tier})</span></span>
                    {a.app_id === me.active_app && <Check className="h-4 w-4 text-blue-600" />}
                  </button>
                ))}
                <div className="mt-1 border-t border-slate-100 pt-1">
                  <button onClick={() => { setMenu(null); nav('/select') }} className="w-full rounded-lg px-2.5 py-2 text-left text-sm text-blue-700 hover:bg-blue-50">All workspaces & provisioning…</button>
                </div>
              </div>
            )}
          </div>
          <div className="flex items-center gap-2">
            <span className="hidden items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-1 text-[11px] font-medium text-emerald-700 sm:inline-flex"><ShieldCheck className="h-3.5 w-3.5" />Engine running locally</span>
            <div className="relative">
              <button onClick={() => setMenu(menu === 'user' ? null : 'user')} className="flex items-center gap-2 rounded-lg px-2 py-1.5 hover:bg-slate-50">
                <span className="flex h-8 w-8 items-center justify-center rounded-full bg-blue-600 text-xs font-semibold text-white">{me.user.display_name.split(' ').map(x => x[0]).slice(0, 2).join('')}</span>
                <span className="hidden text-left leading-tight sm:block"><span className="block text-sm font-medium">{me.user.display_name}</span><span className="block text-[11px] text-slate-500">{me.user.username}</span></span>
              </button>
              {menu === 'user' && (
                <div className="absolute right-0 top-full mt-1 w-56 rounded-xl border border-slate-200 bg-white p-1.5 shadow-xl">
                  <button onClick={() => { setMenu(null); setPw(true) }} className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm hover:bg-slate-50"><KeyRound className="h-4 w-4" />Change password</button>
                  <button onClick={() => logout()} className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-red-600 hover:bg-red-50"><LogOut className="h-4 w-4" />Sign out</button>
                </div>
              )}
            </div>
          </div>
        </header>
        <nav className="flex gap-1 overflow-x-auto border-b border-slate-200 bg-white px-3 py-2 lg:hidden">
          {items.map(it => (
            <NavLink key={it.to} to={it.to} end={it.end} className={({ isActive }) => cx('whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-medium', isActive ? 'bg-blue-50 text-blue-700' : 'text-slate-600')}>{it.label}</NavLink>
          ))}
        </nav>
        <main className="mx-auto w-full max-w-[1400px] flex-1 px-4 py-6 lg:px-8 lg:py-8"><Outlet /></main>
      </div>
      <PasswordModal open={pw} onClose={() => setPw(false)} />
    </div>
  )
}

function PasswordModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const save = async () => {
    setBusy(true)
    try { await api.post('/auth/password', { Current: cur, New: next }); toast('ok', 'Password changed'); onClose(); setCur(''); setNext('') }
    catch (e) { toast('err', String((e as Error).message)) } finally { setBusy(false) }
  }
  return (
    <Modal open={open} onClose={onClose} title="Change password" footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save}>Save</Button></>}>
      <label className="label">Current password</label><input className="input mb-4" type="password" value={cur} onChange={e => setCur(e.target.value)} />
      <label className="label">New password (8+ characters)</label><input className="input" type="password" value={next} onChange={e => setNext(e.target.value)} />
    </Modal>
  )
}
