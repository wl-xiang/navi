import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ArchiveRestore, Database, Globe2, Palette, UserRound, Users } from 'lucide-react'
import { normalizePreferences } from '../../lib/preferences'
import type { Preferences, User } from '../../types'
import { Modal } from '../../components/ui'
import { useUI } from '../theme/UIProvider'
import { AccountPanel } from './panels/AccountPanel'
import { AppearancePanel } from './panels/AppearancePanel'
import { BackupPanel } from './panels/BackupPanel'
import { DataPanel } from './panels/DataPanel'
import { SitePanel } from './panels/SitePanel'
import { UsersPanel } from './panels/UsersPanel'

type Props = { open: boolean; onOpenChange: (open: boolean) => void; initialTab?: string; user: User; onUser: (user: User) => void; onPreferences: (prefs: Preferences) => Promise<void>; onDataChanged: () => void; onLogout: () => void }

export function SettingsDialog({ open, onOpenChange, initialTab = 'account', user, onUser, onPreferences, onDataChanged, onLogout }: Props) {
  const [tab, setTab] = useState('account')
  const { setRadius } = useUI()
  const queryClient = useQueryClient()
  const prefs = normalizePreferences(user.preferences)
  useEffect(() => { if (open) setTab(initialTab) }, [open, initialTab])
  useEffect(() => { if (open) setRadius(prefs.radius) }, [open, prefs.radius, setRadius])
  const changeOpen = (next: boolean) => { if (!next) setRadius(prefs.radius); onOpenChange(next) }
  const tabs: [string, string, typeof UserRound][] = [
    ['account', '账号', UserRound],
    ['appearance', '外观', Palette],
    ['data', '数据与回收站', Database],
    ...(user.role === 'admin' ? [['users', '用户管理', Users], ['site', '网站设置', Globe2], ['backup', '备份恢复', ArchiveRestore]] as [string, string, typeof UserRound][] : []),
  ]
  return <Modal open={open} onOpenChange={changeOpen} title="设置" description="个人偏好、数据与管理功能集中在这里。" wide>
    <div className="settings-tabs">{tabs.map(([id, label, Icon]) => <button key={id} className={tab === id ? 'active' : ''} onClick={() => setTab(id)}><Icon size={15} />{label}</button>)}</div>
    {tab === 'account' && <AccountPanel user={user} onUser={onUser} onLogout={onLogout} />}
    {tab === 'appearance' && <AppearancePanel user={user} onPreferences={onPreferences} />}
    {tab === 'data' && <DataPanel onDataChanged={onDataChanged} />}
    {tab === 'users' && <UsersPanel />}
    {tab === 'site' && <SitePanel onChanged={() => { for (const key of ['public', 'settings', 'site-meta']) void queryClient.invalidateQueries({ queryKey: [key] }) }} />}
    {tab === 'backup' && <BackupPanel onRestored={onLogout} />}
  </Modal>
}
