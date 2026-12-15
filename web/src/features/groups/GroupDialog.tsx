import { useEffect, useState, type FormEvent } from 'react'
import { Search } from 'lucide-react'
import { api } from '../../lib/api'
import type { Group, UserSummary } from '../../types'
import { Button, Field, Input, Modal } from '../../components/ui'
import { Select } from '../../components/dropdown'
import { useUI } from '../theme/UIProvider'

export function GroupDialog({ open, onOpenChange, group, groups, fixedParent, onSave }: { open: boolean; onOpenChange: (open: boolean) => void; group?: Group | null; groups: Group[]; fixedParent?: number; onSave: (name: string, parentID: number) => Promise<void> }) {
  const [name, setName] = useState(''), [parentID, setParentID] = useState(0), [error, setError] = useState(''), [loading, setLoading] = useState(false)
  useEffect(() => { if (open) { setName(group?.name || ''); setParentID(fixedParent ?? group?.parent_id ?? 0); setError('') } }, [open, group, fixedParent])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setLoading(true)
    try {
      await onSave(name, parentID)
      onOpenChange(false)
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '保存失败')
    } finally {
      setLoading(false)
    }
  }
  return <Modal open={open} onOpenChange={onOpenChange} title={group ? '编辑分组' : fixedParent ? '新建子分组' : '新建分组'} description="最多两级；子分组沿用父分组的成员与列数。">
    <form onSubmit={submit} className="form-grid">
      <Field label="分组名称"><Input autoFocus value={name} onChange={e => setName(e.target.value)} maxLength={50} required /></Field>
      {!fixedParent && group?.name !== '未分组' && <Field label="上级分组"><Select value={String(parentID)} onValueChange={value => setParentID(Number(value))} disabled={!!group?.children?.length} options={[{ value: '0', label: '顶层分组' }, ...groups.filter(item => !item.parent_id && item.name !== '未分组' && item.id !== group?.id).map(item => ({ value: String(item.id), label: item.name }))]} /></Field>}
      {error && <p className="danger-text">{error}</p>}
      <div className="form-actions"><Button variant="ghost" onClick={() => onOpenChange(false)}>取消</Button><Button type="submit" loading={loading}>保存</Button></div>
    </form>
  </Modal>
}

export function BatchAddDialog({ open, onOpenChange, groups, onSave }: { open: boolean; onOpenChange: (open: boolean) => void; groups: Group[]; onSave: (groupID: number, urls: string[]) => Promise<void> }) {
  const [urls, setUrls] = useState(''), [groupID, setGroupID] = useState(0), [loading, setLoading] = useState(false), [error, setError] = useState('')
  useEffect(() => { if (open) { setGroupID(groups[0]?.id || 0); setError('') } }, [open, groups])
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const lines = urls.split('\n').map(value => value.trim()).filter(Boolean)
    setLoading(true)
    try {
      await onSave(groupID, lines)
      setUrls('')
      onOpenChange(false)
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '添加失败')
    } finally {
      setLoading(false)
    }
  }
  return <Modal open={open} onOpenChange={onOpenChange} title="批量添加网址" description="每行一个网址，一次最多 50 个；新卡片默认为私有。">
    <form onSubmit={submit} className="form-grid">
      <Field label="添加到分组"><Select value={String(groupID)} onValueChange={value => setGroupID(Number(value))} options={groups.map(group => ({ value: String(group.id), label: group.name }))} /></Field>
      <Field label="网址列表"><textarea className="input textarea" style={{ minHeight: 220 }} value={urls} onChange={e => setUrls(e.target.value)} placeholder={'https://github.com\nhttps://go.dev/doc/'} required /></Field>
      {error && <p className="danger-text">{error}</p>}
      <div className="form-actions"><Button variant="ghost" type="button" onClick={() => onOpenChange(false)}>取消</Button><Button type="submit" loading={loading}>批量添加</Button></div>
    </form>
  </Modal>
}

export function MemberDialog({ open, onOpenChange, group }: { open: boolean; onOpenChange: (open: boolean) => void; group: Group | null }) {
  const [query, setQuery] = useState(''), [selected, setSelected] = useState<number[]>([]), [results, setResults] = useState<UserSummary[]>([])
  const { toast } = useUI()
  useEffect(() => {
    if (!open || !group) return
    void api.get<UserSummary[]>(`/api/groups/${group.id}/members`).then(members => setSelected(members.map(user => user.id)))
  }, [open, group])
  useEffect(() => {
    if (!open) return
    const timer = setTimeout(() => { void api.get<UserSummary[]>(`/api/users/search?q=${encodeURIComponent(query)}`).then(setResults).catch(() => undefined) }, 200)
    return () => clearTimeout(timer)
  }, [query, open])
  if (!group) return null
  const save = async () => {
    try {
      await api.put(`/api/groups/${group.id}/members`, { user_ids: selected })
      toast('分组成员已更新')
      onOpenChange(false)
    } catch (error) {
      toast(error instanceof Error ? error.message : '保存失败', 'error')
    }
  }
  return <Modal open={open} onOpenChange={onOpenChange} title={`${group.name} · 成员`} description="成员可只读查看分组内“分组可见”和“公开”的卡片，包括所有子分组。">
    <div className="form-grid">
      <div className="search-box"><Search size={17} /><Input value={query} onChange={e => setQuery(e.target.value)} placeholder="按用户名或昵称搜索" aria-label="搜索可添加的成员" /></div>
      <div className="user-list">{results.map(user => <label className="user-row" key={user.id}><input type="checkbox" checked={selected.includes(user.id)} onChange={() => setSelected(current => current.includes(user.id) ? current.filter(id => id !== user.id) : [...current, user.id])} /><div><h4>{user.display_name || user.username}</h4><p>{user.username}</p></div></label>)}</div>
      <div className="form-actions"><Button variant="ghost" onClick={() => onOpenChange(false)}>取消</Button><Button onClick={() => void save()}>保存成员</Button></div>
    </div>
  </Modal>
}
