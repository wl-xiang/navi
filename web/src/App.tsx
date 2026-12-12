import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './lib/api'
import { Spinner } from './components/ui'
import { PublicPage } from './PublicPage'
import { LoginPage } from './features/auth/LoginPage'
import { Workspace } from './Workspace'
import type { SiteSettings, User } from './types'

const defaultDescription = '离线优先的团队导航'
function SiteMetadata() {
  const { data } = useQuery({ queryKey: ['site-meta'], queryFn: () => api.get<SiteSettings>('/api/public/settings'), staleTime: 10000 })
  useEffect(() => {
    const name = (data?.site_title || '').trim() || 'Navi'
    const displayName = name.toLowerCase() === 'navi' ? 'Navi' : name
    const description = (data?.site_description || '').trim() || defaultDescription
    document.title = `${displayName} - ${description}`
    let icon = document.querySelector<HTMLLinkElement>('link[rel~="icon"]')
    if (!icon) { icon = document.createElement('link'); icon.rel = 'icon'; document.head.append(icon) }
    icon.type = 'image/svg+xml'; icon.href = data?.site_favicon ? `/files/${data.site_favicon}` : '/favicon.svg'
    let meta = document.querySelector<HTMLMetaElement>('meta[name="description"]')
    if (!meta) { meta = document.createElement('meta'); meta.name = 'description'; document.head.append(meta) }
    meta.content = description
  }, [data])
  return null
}

export function App() {
  const queryClient = useQueryClient()
  const { data: user, isLoading } = useQuery({ queryKey: ['me'], queryFn: api.me, retry: false, staleTime: 30000 })
  const [screen, setScreen] = useState<'public' | 'login' | 'home'>(() => location.pathname === '/login' || location.pathname === '/add' ? 'login' : 'public')
  useEffect(() => { const reset = () => { queryClient.setQueryData(['me'], null); setScreen('login') }; window.addEventListener('navi:unauthorized', reset); return () => window.removeEventListener('navi:unauthorized', reset) }, [queryClient])
  useEffect(() => { if (user && screen === 'login' && location.pathname !== '/add') setScreen('home') }, [user, screen])
  let content
  if (isLoading) content = <Spinner label="正在打开 Navi" />
  else if (!user) content = screen === 'login' ? <LoginPage onBack={() => { history.pushState({}, '', '/'); setScreen('public') }} onSuccess={(logged: User) => { queryClient.setQueryData(['me'], logged); if (location.pathname === '/login') history.replaceState({}, '', '/'); setScreen('home') }} /> : <PublicPage onLogin={() => { history.pushState({}, '', '/login'); setScreen('login') }} />
  else content = screen === 'public' ? <PublicPage onBack={() => setScreen('home')} /> : <Workspace user={user} onPublic={() => setScreen('public')} onLogout={() => { queryClient.clear(); queryClient.setQueryData(['me'], null); history.pushState({}, '', '/'); setScreen('public') }} />
  return <><SiteMetadata />{content}</>
}
