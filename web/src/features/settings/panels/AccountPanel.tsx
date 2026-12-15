import { useEffect, useState, type FormEvent } from 'react'
import { Check, KeyRound, UserRound, UserRoundCog } from 'lucide-react'
import { api } from '../../../lib/api'
import type { User } from '../../../types'
import { Button, Field, Input } from '../../../components/ui'
import { useUI } from '../../theme/UIProvider'

// AccountPanel 账号资料与密码修改。
export function AccountPanel({ user, onUser, onLogout }: { user: User; onUser: (user: User) => void; onLogout: () => void }) {
  const { toast } = useUI()
  const [displayName, setDisplayName] = useState(user.display_name), [currentPassword, setCurrentPassword] = useState(''), [newPassword, setNewPassword] = useState('')
  useEffect(() => { setDisplayName(user.display_name) }, [user.display_name])
  const saveProfile = async (event: FormEvent) => {
    event.preventDefault()
    onUser(await api.put<User>('/api/auth/profile', { display_name: displayName }))
    toast('昵称已保存')
  }
  const changePassword = async (event: FormEvent) => {
    event.preventDefault()
    try {
      await api.put('/api/auth/password', { current_password: currentPassword, new_password: newPassword })
      toast('密码已修改，请重新登录')
      onLogout()
    } catch (error) {
      toast(error instanceof Error ? error.message : '修改失败', 'error')
    }
  }
  return <div className="settings-section">
    <form onSubmit={saveProfile} className="form-grid">
      <Field label={<><UserRound size={15} />登录用户名</>}><Input value={user.username} disabled /></Field>
      <Field label={<><UserRoundCog size={15} />昵称</>} hint="昵称用于公开页和共享分组，留空时显示用户名。"><Input value={displayName} onChange={event => setDisplayName(event.target.value)} /></Field>
      <Button type="submit"><Check size={16} />保存昵称</Button>
    </form>
    <form onSubmit={changePassword} className="form-grid">
      <h3 className="icon-heading"><KeyRound size={18} />修改密码</h3>
      <Field label="当前密码"><Input type="password" value={currentPassword} onChange={event => setCurrentPassword(event.target.value)} autoComplete="current-password" required /></Field>
      <Field label="新密码"><Input type="password" value={newPassword} onChange={event => setNewPassword(event.target.value)} minLength={8} autoComplete="new-password" required /></Field>
      <Button type="submit"><KeyRound size={16} />修改密码</Button>
    </form>
  </div>
}
