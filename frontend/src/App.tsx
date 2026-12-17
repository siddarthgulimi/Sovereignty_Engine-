import { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { HashRouter, Navigate, Route, Routes } from 'react-router-dom'
import { api, setCsrf } from './api'
import type { Me } from './types'
import { Spinner, ToastProvider } from './components/ui'
import Layout from './components/Layout'
import Login from './pages/Login'
import Overview from './pages/Overview'
import ATAG from './pages/ATAG'
import Transmissions from './pages/Transmissions'
import Storage from './pages/Storage'
import Flags from './pages/Flags'
import Settings from './pages/Settings'
import Lab from './pages/Lab'
import Audit from './pages/Audit'
import Admin from './pages/Admin'

interface AuthState {
  me: Me | null
  refresh: () => Promise<void>
  switchApp: (id: string) => Promise<void>
  logout: () => Promise<void>
  setMe: (m: Me | null) => void
  version: number // bumps on app switch so pages reload
}
const Auth = createContext<AuthState>(null as unknown as AuthState)
export const useAuth = () => useContext(Auth)

export default function App() {
  const [me, setMeState] = useState<Me | null>(null)
  const [ready, setReady] = useState(false)
  const [version, setVersion] = useState(0)

  const setMe = useCallback((m: Me | null) => {
    setMeState(m)
    if (m) setCsrf(m.csrf)
  }, [])
  const refresh = useCallback(async () => {
    try { setMe(await api.get<Me>('/auth/me')) } catch { setMe(null) }
  }, [setMe])
  const switchApp = useCallback(async (id: string) => {
    setMe(await api.post<Me>('/auth/switch', { app_id: id }))
    setVersion(v => v + 1)
  }, [setMe])
  const logout = useCallback(async () => {
    try { await api.post('/auth/logout') } catch { /* ignore */ }
    setMe(null)
  }, [setMe])

  useEffect(() => { refresh().finally(() => setReady(true)) }, [refresh])
  useEffect(() => {
    const h = () => setMe(null)
    window.addEventListener('sov:logout', h)
    return () => window.removeEventListener('sov:logout', h)
  }, [setMe])

  if (!ready) return <Spinner label="Starting the Sovereignty Engine…" />
  return (
    <Auth.Provider value={{ me, refresh, switchApp, logout, setMe, version }}>
      <ToastProvider>
        <HashRouter>
          {!me ? (
            <Routes><Route path="*" element={<Login />} /></Routes>
          ) : (
            <Routes>
              <Route path="/select" element={<Login selectOnly />} />
              <Route element={<Layout />}>
                <Route path="/" element={<Overview key={version} />} />
                <Route path="/atag" element={<ATAG key={version} />} />
                <Route path="/transmissions" element={<Transmissions key={version} />} />
                <Route path="/storage" element={<Storage key={version} />} />
                <Route path="/flags" element={<Flags key={version} />} />
                <Route path="/lab" element={<Lab key={version} />} />
                <Route path="/settings" element={<Settings key={version} />} />
                <Route path="/audit" element={<Audit key={version} />} />
                <Route path="/admin" element={me.user.team_admin ? <Admin key={version} /> : <Navigate to="/" />} />
                <Route path="*" element={<Navigate to="/" />} />
              </Route>
            </Routes>
          )}
        </HashRouter>
      </ToastProvider>
    </Auth.Provider>
  )
}
