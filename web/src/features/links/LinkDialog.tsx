import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { CaseUpper, Check, ImagePlus, Link2, Search, SquarePlus, Type } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../lib/api'
import { formatDate } from '../../lib/links'
import type { Group, IconItem, Link, Visibility } from '../../types'
import { Button, Field, Input, Modal, Textarea } from '../../components/ui'
import { Select } from '../../components/dropdown'

export type LinkForm = { group_id: number; title: string; url: string; alt_url: string; remark: string; visibility: Visibility; icon_source: string; icon_key: string }

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  link?: Link | null
  groups: Group[]
  initialGroup?: number
  initialURL?: string
  initialTitle?: string
  onSave: (form: LinkForm, iconFile: File | null) => Promise<void>
}

export function LinkDialog({ open, onOpenChange, link, groups, initialGroup = 0, initialURL = '', initialTitle = '', onSave }: Props) {
  const editableGroups = useMemo(() => groups.filter(group => group.name !== '未分组' || groups.length === 1), [groups])
  const empty = (): LinkForm => ({
    group_id: initialGroup || editableGroups[0]?.id || groups[0]?.id || 0,
    title: initialTitle,
    url: initialURL,
    alt_url: '',
    remark: '',
    visibility: 'private',
    icon_source: 'auto',
    icon_key: '',
  })
  const [form, setForm] = useState<LinkForm>(empty), [iconFile, setIconFile] = useState<File | null>(null), [saving, setSaving] = useState(false), [error, setError] = useState(''), [picker, setPicker] = useState(false), [iconSearch, setIconSearch] = useState('')
  const { data: icons = [] } = useQuery({ queryKey: ['icons'], queryFn: () => api.get<IconItem[]>('/api/icons/library'), enabled: picker })
  useEffect(() => {
    if (!open) return
    setForm(link ? { group_id: link.group_id, title: link.title, url: link.url, alt_url: link.alt_url, remark: link.remark, visibility: link.visibility, icon_source: link.icon_source, icon_key: link.icon_key } : empty())
    setIconFile(null)
    setError('')
  }, [open, link, initialURL, initialTitle, initialGroup])
  const set = <K extends keyof LinkForm>(key: K, value: LinkForm[K]) => setForm(current => ({ ...current, [key]: value }))
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setSaving(true)
    setError('')
    try {
      await onSave(form, iconFile)
      onOpenChange(false)
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }
  const filteredIcons = icons.filter(icon => `${icon.name} ${icon.category} ${icon.keywords.join(' ')}`.toLowerCase().includes(iconSearch.toLowerCase()))
  const currentGroup = groups.find(group => group.id === form.group_id)
  return <>
    <Modal open={open} onOpenChange={onOpenChange} title={link ? '编辑卡片' : '添加网址'} description="网址仅会保存到你的导航；标题和图标由服务器在后台获取。">
      <form onSubmit={submit} className="form-grid">
        <Field label={<><Link2 size={15} />完整网址</>}>
          <Input type="text" inputMode="url" autoFocus value={form.url} onChange={e => set('url', e.target.value)} placeholder="https://example.com/path" required />
        </Field>
        <div className="form-row">
          <Field label={<><Type size={15} />标题</>}>
            <Input value={form.title} onChange={e => set('title', e.target.value)} placeholder="留空则使用网页标题" />
          </Field>
          <Field label="所属分组">
            <Select value={String(form.group_id)} onValueChange={value => set('group_id', Number(value))} options={groups.map(group => ({ value: String(group.id), label: group.parent_id ? `　└ ${group.name}` : group.name }))} />
          </Field>
        </div>
        <Field label="备用网址" hint="右键卡片可打开备用网址；它不参与标题、图标获取和重复判断。">
          <Input value={form.alt_url} onChange={e => set('alt_url', e.target.value)} placeholder="可选" />
        </Field>
        <Field label="备注">
          <Textarea value={form.remark} onChange={e => set('remark', e.target.value)} placeholder="记录这个网址的用途、账号范围或注意事项" />
        </Field>
        <div className="form-row">
          <Field label="可见范围">
            <Select value={form.visibility} onValueChange={value => set('visibility', value as Visibility)} options={[{ value: 'private', label: '私有' }, { value: 'grouped', label: '分组可见', disabled: currentGroup?.name === '未分组' }, { value: 'public', label: '公开' }]} />
          </Field>
          <Field label="图标来源">
            <Select value={form.icon_source} onValueChange={value => { setForm(current => ({ ...current, icon_source: value, icon_key: '' })); setIconFile(null) }} options={[{ value: 'auto', label: '自动抓取' }, { value: 'library', label: '内置图标库' }, { value: 'upload', label: '上传图片或 SVG' }, { value: 'url', label: '图标地址' }, { value: 'letter', label: '域名首字母' }, { value: 'title', label: '标题首字' }]} />
          </Field>
        </div>
        {form.icon_source === 'title' && <p className="muted icon-hint"><CaseUpper size={15} />使用标题的第一个字符生成彩色图标，例如“百度”显示“百”。</p>}
        {form.icon_source === 'library' && <div><Button type="button" variant="secondary" onClick={() => setPicker(true)}><ImagePlus size={16} /> {form.icon_key.startsWith('lib:') ? `已选择 ${form.icon_key.slice(4)}` : '选择内置图标'}</Button></div>}
        {form.icon_source === 'url' && <Field label="图标地址"><Input value={form.icon_key} onChange={e => set('icon_key', e.target.value)} placeholder="https://example.com/icon.png" required /></Field>}
        {form.icon_source === 'upload' && <Field label="自定义图标" hint="支持 PNG、JPEG、GIF、WebP 和清理后的 SVG。"><Input type="file" accept="image/png,image/jpeg,image/gif,image/webp,image/svg+xml" onChange={e => setIconFile(e.target.files?.[0] || null)} required={!iconFile && !form.icon_key} /></Field>}
        {link && <p className="muted">已打开 {link.click_count} 次 · 最近打开：{formatDate(link.last_opened_at)}</p>}
        {error && <p className="danger-text" role="alert">{error}</p>}
        <div className="form-actions">
          <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>取消</Button>
          <Button type="submit" loading={saving}>{link ? <><Check size={16} />保存修改</> : <><SquarePlus size={17} />添加卡片</>}</Button>
        </div>
      </form>
    </Modal>
    <Modal open={picker} onOpenChange={setPicker} title="内置图标库" description={`${icons.length} 个离线 SVG 图标，可按名称或关键词搜索。`} wide>
      <div className="search-box"><Search size={17} /><Input value={iconSearch} onChange={e => setIconSearch(e.target.value)} placeholder="搜索图标" aria-label="搜索内置图标" /></div>
      <div className="icon-library">{filteredIcons.map(icon => <button type="button" className="icon-choice" key={icon.id} onClick={() => { set('icon_key', `lib:${icon.id}`); setPicker(false) }}><img src={`/api/icons/library/${icon.id}.svg`} alt="" /><span>{icon.name}</span></button>)}</div>
    </Modal>
  </>
}
