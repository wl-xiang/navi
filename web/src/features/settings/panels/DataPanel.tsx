import { useState } from 'react'
import { ArchiveRestore, Copy, Database, Download, FileUp, Globe2, ShieldCheck, Trash2 } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../../lib/api'
import { downloadUrl, formatDate } from '../../../lib/links'
import type { TrashItem } from '../../../types'
import { Badge, Button, ConfirmDialog, Spinner } from '../../../components/ui'
import { useUI } from '../../theme/UIProvider'

// DataPanel 失效检测、导入导出、书签代码与回收站。
export function DataPanel({ onDataChanged }: { onDataChanged: () => void }) {
  const { toast } = useUI()
  const [bookmarkCopied, setBookmarkCopied] = useState(false)
  const bookmarklet = `javascript:(()=>{window.open('${location.origin}/add?url='+encodeURIComponent(location.href)+'&title='+encodeURIComponent(document.title),'_blank')})()`
  const importFile = async (file?: File) => {
    if (!file) return
    try {
      const result = await api.upload<{ groups: number; links: number; skipped: number }>('/api/links/import', file)
      toast(`导入完成：${result.groups} 个分组，${result.links} 张卡片，跳过 ${result.skipped} 条`)
      onDataChanged()
    } catch (error) {
      toast(error instanceof Error ? error.message : '导入失败', 'error')
    }
  }
  const checkLinks = async () => {
    try {
      const status = await api.post<{ running: boolean }>('/api/links/check')
      if (!status.running) {
        toast('检测正在进行中')
        return
      }
      toast('已开始检测，标记会逐个更新')
      const timer = window.setInterval(async () => {
        try {
          const current = await api.get<{ running: boolean; total: number; failed: number }>('/api/links/check/status')
          onDataChanged()
          if (!current.running) {
            clearInterval(timer)
            toast(`共检测 ${current.total} 张卡片，其中 ${current.failed} 张无法访问或已不存在`)
          }
        } catch {
          clearInterval(timer)
        }
      }, 1200)
    } catch (error) {
      toast(error instanceof Error ? error.message : '无法开始检测', 'error')
    }
  }
  return <div className="settings-section">
    <div className="setting-row">
      <div><h4><ShieldCheck size={17} />失效检测</h4><p>逐个访问自己的卡片；401、403 和 5xx 仍视为可访问。</p></div>
      <Button onClick={() => void checkLinks()}><ShieldCheck size={16} />立即检测</Button>
    </div>
    <div className="setting-row">
      <div><h4><FileUp size={17} />导入书签或 JSON</h4><p>支持浏览器书签 HTML 和 navi 导出的 JSON，最多 5000 条。自定义图标不随个人 JSON 迁移，整站备份才包含图标。</p></div>
      <label className="button button-secondary button-md"><FileUp size={16} />选择文件<input hidden type="file" accept=".html,.json,text/html,application/json" onChange={event => { void importFile(event.target.files?.[0]); event.target.value = '' }} /></label>
    </div>
    <div className="setting-row">
      <div><h4><Download size={17} />导出我的数据</h4><p>JSON 可重新导入；书签 HTML 可导入浏览器。</p></div>
      <div className="inline"><Button variant="secondary" onClick={() => downloadUrl('/api/links/export', 'navi-export.json')}><Download size={16} />JSON</Button><Button variant="secondary" onClick={() => downloadUrl('/api/links/export.html', 'navi-bookmarks.html')}><Download size={16} />书签 HTML</Button></div>
    </div>
    <div className="setting-row">
      <div><h4><Copy size={17} />“添加到 navi”书签</h4><p>复制代码，新建浏览器书签并把代码粘贴到网址栏。</p></div>
      <Button variant="secondary" onClick={async () => { await navigator.clipboard.writeText(bookmarklet); setBookmarkCopied(true) }}><Copy size={16} />{bookmarkCopied ? '已复制' : '复制代码'}</Button>
    </div>
    <pre className="bookmark-code">{bookmarklet}</pre>
    <TrashPanel onDataChanged={onDataChanged} />
  </div>
}

function TrashPanel({ onDataChanged }: { onDataChanged: () => void }) {
  const { data, isLoading, refetch } = useQuery({ queryKey: ['trash'], queryFn: () => api.get<TrashItem[]>('/api/trash') })
  const { toast } = useUI()
  const [purgeTarget, setPurgeTarget] = useState<TrashItem | null>(null)
  const [purging, setPurging] = useState(false)
  const restore = async (item: TrashItem) => {
    await api.post('/api/trash/restore', { ids: [item.id], kind: item.kind })
    toast('已恢复')
    await refetch()
    onDataChanged()
  }
  const purge = async (item: TrashItem) => {
    setPurging(true)
    try {
      await api.delete('/api/trash', { ids: [item.id], kind: item.kind })
      toast('已彻底删除')
      setPurgeTarget(null)
      await refetch()
      onDataChanged()
    } catch (error) {
      toast(error instanceof Error ? error.message : '彻底删除失败', 'error')
    } finally {
      setPurging(false)
    }
  }
  return <section>
    <div className="setting-row"><div><h3 className="icon-heading"><ArchiveRestore size={19} />回收站</h3><p>删除的内容保留 30 天；原分组不存在时，卡片恢复到“未分组”。</p></div><ArchiveRestore /></div>
    {isLoading ? <Spinner /> : <div className="trash-list">{data?.length === 0 && <p className="muted">回收站为空。</p>}{data?.map(item => <div className="trash-row" key={`${item.kind}-${item.id}`}><div><h4>{item.kind === 'group' ? <Database size={14} /> : <Globe2 size={14} />}{item.name} <Badge>{item.kind === 'group' ? '分组' : '卡片'}</Badge></h4><p>{item.group_name || '—'} · 删除于 {formatDate(item.deleted_at)} · 剩余 {item.days_left} 天</p></div><Button size="sm" variant="secondary" onClick={() => void restore(item)}><ArchiveRestore size={14} />恢复</Button><Button size="sm" variant="ghost" aria-label={`彻底删除 ${item.name}`} onClick={() => setPurgeTarget(item)}><Trash2 size={15} /></Button></div>)}</div>}
    <ConfirmDialog open={!!purgeTarget} onOpenChange={open => { if (!open) setPurgeTarget(null) }} title={`彻底删除"${purgeTarget?.name || ''}"`} description="彻底删除后无法恢复。" confirmLabel="彻底删除" danger loading={purging} onConfirm={() => { if (purgeTarget) void purge(purgeTarget) }} />
  </section>
}
