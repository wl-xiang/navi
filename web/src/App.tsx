import { useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './lib/api'
import { currentPath, navigate, subscribePath } from './lib/router'
import { Spinner } from './components/ui'
import { PublicPage } from './PublicPage'
import { LoginPage } from './features/auth/LoginPage'
import { Workspace } from './features/workspace/Workspace'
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
    // MIME 跟随实际上传文件扩展名，不再对所有 favicon 一律写 image/svg+xml。
    const iconExt = (data?.site_favicon || '').split('.').pop()?.toLowerCase() || ''
    icon.type = ({ svg: 'image/svg+xml', png: 'image/png', ico: 'image/x-icon', jpg: 'image/jpeg', jpeg: 'image/jpeg', webp: 'image/webp', gif: 'image/gif' } as Record<string, string>)[iconExt] || 'image/svg+xml'
    icon.href = data?.site_favicon ? `/files/${data.site_favicon}` : '/favicon.svg'
    let meta = document.querySelector<HTMLMetaElement>('meta[name="description"]')
    if (!meta) { meta = document.createElement('meta'); meta.name = 'description'; document.head.append(meta) }
    meta.content = description
  }, [data])
  return null
}

type Screen = 'public' | 'login' | 'home'

export function App() {
  const queryClient = useQueryClient()
  const { data: user, isLoading } = useQuery({ queryKey: ['me'], queryFn: api.me, retry: false, staleTime: 30000 })
  const [path, setPath] = useState(currentPath())
  useEffect(() => subscribePath(setPath), [])
  useEffect(() => { if (user && path === '/login') navigate('/', true) }, [user, path])

  // 身份失效（会话过期或被禁用）时清空全部业务缓存，避免换账号后看到上一账号的数据。
  useEffect(() => {
    const reset = () => {
      queryClient.clear()
      queryClient.setQueryData(['me'], null)
      navigate('/login', true)
    }
    window.addEventListener('navi:unauthorized', reset)
    return () => window.removeEventListener('navi:unauthorized', reset)
  }, [queryClient])

  const screen = useMemo<Screen>(() => {
    // 已登录用户访问 /login 直接回到工作区，不再展示无意义的登录表单。
    if (path === '/login') return user ? 'home' : 'login'
    if (path === '/public') return 'public'
    if (path === '/add') return user ? 'home' : 'login'
    return user ? 'home' : 'public'
  }, [path, user])

  const onLoggedIn = (logged: User) => {
    queryClient.setQueryData(['me'], logged)
    if (currentPath() === '/login') navigate('/', true)
  }

  let content
  if (isLoading) content = <Spinner label="正在打开 Navi" />
  else if (!user) content = screen === 'login'
    ? <LoginPage onBack={() => navigate('/')} onSuccess={onLoggedIn} />
    : <PublicPage onLogin={() => navigate('/login')} />
  else content = screen === 'public'
    ? <PublicPage onBack={() => navigate('/')} />
    : <Workspace user={user} onPublic={() => navigate('/public')} onLogout={() => { queryClient.clear(); queryClient.setQueryData(['me'], null); navigate('/public', true) }} />
  return <><SiteMetadata />{content}</>
}
