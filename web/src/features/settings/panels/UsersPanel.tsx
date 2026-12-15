import { useState, type FormEvent } from 'react'
import { KeyRound, ShieldCheck, Trash2, UserPlus, UserRound, UserRoundCog } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../../lib/api'
import { formatDate } from '../../../lib/links'
import type { User } from '../../../types'
import { Badge, Button, Field, Input } from '../../../components/ui'
import { useUI } from '../../theme/UIProvider'

// UsersPanel 管理员的用户管理面板。
export function UsersPanel() {
  const { data: users, refetch } = useQuery({ queryKey: ['users'], queryFn: () => api.get<User[]>('/api/users') })
  const { toast } = useUI()
  const [username, setUsername] = useState(''), [displayName, setDisplayName] = useState(''), [password, setPassword] = useState('')
  const create = async (event: FormEvent) => {
    event.preventDefault()
    try {
      await api.post('/api/users', { username, display_name: displayName, password })
      setUsername('')
      setDisplayName('')
      setPassword('')
      await refetch()
      toast('用户已创建')
    } catch (error) {
      toast(error instanceof Error ? error.message : '创建失败', 'error')
    }
  }
  const reset = async (user: User) => {
    const value = prompt(`为 ${user.username} 设置新密码（至少 8 位）`)
    if (!value) return
    try {
      await api.patch(`/api/users/${user.id}`, { password: value })
      toast('密码已重置')
    } catch (error) {
      toast(error instanceof Error ? error.message : '重置失败', 'error')
    }
  }
  const toggle = async (user: User) => {
    try {
      await api.patch(`/api/users/${user.id}`, { disabled: !user.disabled })
      await refetch()
      toast(user.disabled ? '用户已启用' : '用户已禁用并下线')
    } catch (error) {
      toast(error instanceof Error ? error.message : '状态修改失败', 'error')
    }
  }
  const remove = async (user: User) => {
    if (!confirm(`确定删除用户"${user.username}"吗？该用户的分组和卡片也会删除，此操作不可恢复。`)) return
    try {
      await api.delete(`/api/users/${user.id}`)
      await refetch()
      toast('用户及其数据已删除')
    } catch (error) {
      toast(error instanceof Error ? error.message : '删除失败', 'error')
    }
  }
  return <div className="settings-section">
    <div className="panel-heading"><UserRoundCog size={23} /><div><h3>用户管理</h3><p>新增用户、重置密码、禁用或删除账号。管理员账号不可删除。</p></div></div>
    <form onSubmit={create} className="form-row user-create">
      <Field label="用户名"><Input value={username} onChange={event => setUsername(event.target.value)} required /></Field>
      <Field label="昵称"><Input value={displayName} onChange={event => setDisplayName(event.target.value)} /></Field>
      <Field label="初始密码"><Input type="password" minLength={8} value={password} onChange={event => setPassword(event.target.value)} required /></Field>
      <Button type="submit"><UserPlus size={16} />创建用户</Button>
    </form>
    <div className="user-list">{users?.map(user => <div className="user-row" key={user.id}><div><h4>{user.role === 'admin' ? <ShieldCheck size={15} /> : <UserRound size={15} />}{user.display_name || user.username} <Badge>{user.role === 'admin' ? '管理员' : user.disabled ? '已禁用' : '用户'}</Badge></h4><p>{user.username} · 创建于 {formatDate(user.created_at)}</p></div><Button size="sm" variant="secondary" onClick={() => void reset(user)}><KeyRound size={14} />重置密码</Button>{user.role !== 'admin' && <><Button size="sm" variant={user.disabled ? 'primary' : 'secondary'} onClick={() => void toggle(user)}>{user.disabled ? '启用' : '禁用'}</Button><Button size="sm" variant="danger" onClick={() => void remove(user)}><Trash2 size={14} />删除</Button></>}</div>)}</div>
  </div>
}
