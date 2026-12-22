import { useState, type FormEvent } from 'react'
import { ArrowLeft, LogIn } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../lib/api'
import type { PublicData, User } from '../../types'
import { Button, Input, Field, Logo } from '../../components/ui'
import { ThemeToggle } from '../theme/ThemeToggle'

export function LoginPage({ onSuccess, onBack }: { onSuccess: (user: User) => void; onBack: () => void }) {
  const { data } = useQuery({ queryKey: ['public'], queryFn: () => api.get<PublicData>('/api/public/links'), staleTime: 60000 })
  // 不再预填默认管理员账号，避免把「admin/admin1234」这种弱默认组合固化在界面上。
  const [username, setUsername] = useState(''), [password, setPassword] = useState(''), [error, setError] = useState(''), [loading, setLoading] = useState(false)
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError('')
    setLoading(true)
    try {
      onSuccess(await api.post<User>('/api/auth/login', { username, password }))
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '登录失败')
    } finally {
      setLoading(false)
    }
  }
  return <main className="login-page"><div className="login-card">
    <div className="login-top"><button className="back-link" onClick={onBack}><ArrowLeft size={16} /> 返回公开页</button><ThemeToggle /></div>
    <Logo title={data?.settings.site_title || 'Navi'} logo={data?.settings.site_logo} large />
    <p className="login-welcome">{data?.settings.welcome_text || '把常用的网站，放在一个地方。'}</p>
    <form onSubmit={submit} className="form-grid">
      <Field label="用户名"><Input autoFocus autoComplete="username" value={username} onChange={e => setUsername(e.target.value)} required /></Field>
      <Field label="密码"><Input type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} required /></Field>
      {error && <p className="danger-text" role="alert">{error}</p>}
      <Button type="submit" loading={loading}><LogIn size={17} /> 登录</Button>
    </form>
  </div></main>
}