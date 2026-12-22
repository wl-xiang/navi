import { useState, type FormEvent } from 'react'
import { DatabaseBackup, Upload } from 'lucide-react'
import { api } from '../../../lib/api'
import { Button, ConfirmDialog, Field, Input } from '../../../components/ui'
import { useUI } from '../../theme/UIProvider'

// BackupPanel 整站备份下载与恢复。
export function BackupPanel({ onRestored }: { onRestored: () => void }) {
  const { toast } = useUI()
  const [file, setFile] = useState<File | null>(null), [password, setPassword] = useState(''), [loading, setLoading] = useState(false), [confirmOpen, setConfirmOpen] = useState(false)
  const backup = async () => {
    try {
      const blob = await api.post<Blob>('/api/backup')
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = 'navi-backup.zip'
      anchor.click()
      URL.revokeObjectURL(url)
    } catch (error) {
      toast(error instanceof Error ? error.message : '备份失败', 'error')
    }
  }
  const restore = async (event: FormEvent) => {
    event.preventDefault()
    if (!file) return
    setConfirmOpen(true)
  }
  const confirmRestore = async () => {
    if (!file) return
    setLoading(true)
    try {
      await api.upload('/api/restore', file, { password })
      setConfirmOpen(false)
      toast('恢复完成，请重新登录')
      onRestored()
    } catch (error) {
      setConfirmOpen(false)
      toast(error instanceof Error ? error.message : '恢复失败', 'error')
    } finally {
      setLoading(false)
    }
  }
  return <div className="settings-section">
    <div className="panel-heading"><DatabaseBackup size={23} /><div><h3>备份与恢复</h3><p>备份包含所有用户数据，请妥善保管下载文件。</p></div></div>
    <div className="setting-row"><div><h4><DatabaseBackup size={17} />下载整站备份</h4><p>包含所有用户、数据库一致性快照、上传的背景图和图标。</p></div><Button onClick={() => void backup()}><DatabaseBackup size={16} />下载备份</Button></div>
    <form onSubmit={restore} className="form-grid">
      <h3 className="icon-heading"><Upload size={18} />恢复整站数据</h3>
      <p className="danger-text">当前全部数据会被替换。操作前会自动另存当前数据目录。</p>
      <Field label="备份文件"><Input type="file" accept=".zip,application/zip" onChange={event => setFile(event.target.files?.[0] || null)} required /></Field>
      <Field label="再次输入管理员密码"><Input type="password" value={password} onChange={event => setPassword(event.target.value)} required /></Field>
      <Button type="submit" variant="danger" loading={loading}><Upload size={16} />恢复并重新登录</Button>
    </form>
    <ConfirmDialog open={confirmOpen} onOpenChange={setConfirmOpen} title="确认恢复整站数据" description="恢复会替换当前全部数据，并保留恢复前副本。确定继续吗？" confirmLabel="确认恢复" danger loading={loading} onConfirm={confirmRestore} />
  </div>
}
