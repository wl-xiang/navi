import { useEffect, useState, type FormEvent } from 'react'
import { Check, FileText, Globe2, Image } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../../lib/api'
import type { SiteSettings } from '../../../types'
import { Button, Field, Input } from '../../../components/ui'
import { useUI } from '../../theme/UIProvider'

// SitePanel 站点名称、说明、Logo 与 favicon。
export function SitePanel({ onChanged }: { onChanged: () => void }) {
  const { data } = useQuery({ queryKey: ['settings'], queryFn: () => api.get<SiteSettings>('/api/settings') })
  const [form, setForm] = useState<SiteSettings>({ site_title: 'Navi', site_logo: '', site_favicon: '', site_description: '离线优先的团队导航', welcome_text: '' })
  const { toast } = useUI()
  useEffect(() => { if (data) setForm(data) }, [data])
  const save = async (event: FormEvent) => {
    event.preventDefault()
    try {
      await api.put('/api/settings', form)
      toast('网站设置已保存')
      onChanged()
    } catch (error) {
      toast(error instanceof Error ? error.message : '保存失败', 'error')
    }
  }
  const upload = async (file: File | undefined, field: 'site_logo' | 'site_favicon') => {
    if (!file) return
    const result = await api.upload<{ key: string }>('/api/files', file)
    setForm(current => ({ ...current, [field]: result.key }))
  }
  return <form onSubmit={save} className="form-grid">
    <div className="panel-heading"><Globe2 size={23} /><div><h3>网站设置</h3><p>配置站点名称、浏览器标签页、公开页欢迎文字和品牌图标。</p></div></div>
    <Field label="网站名称"><Input value={form.site_title} maxLength={100} onChange={event => setForm({ ...form, site_title: event.target.value })} required /></Field>
    <Field label={<><FileText size={15} />网站说明</>} hint="显示在浏览器标题和公开页，格式为“网站名称 - 网站说明”。"><textarea className="input" rows={3} maxLength={200} value={form.site_description} onChange={event => setForm({ ...form, site_description: event.target.value })} placeholder="例如：离线优先的团队导航" /></Field>
    <Field label="欢迎文字"><Input value={form.welcome_text} onChange={event => setForm({ ...form, welcome_text: event.target.value })} /></Field>
    <div className="site-asset-grid">
      <Field label="网站 Logo" hint="用于页面品牌区域，支持常见图片格式。"><Input type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" onChange={event => void upload(event.target.files?.[0], 'site_logo')} />{form.site_logo && <img className="site-asset-preview" src={`/files/${form.site_logo}`} alt="网站 Logo 预览" />}</Field>
      <Field label={<><Image size={15} />浏览器 Favicon</>} hint="仅支持 SVG；留空时使用 Navi 默认图标。"><Input type="file" accept=".svg,image/svg+xml" onChange={event => void upload(event.target.files?.[0], 'site_favicon')} /><img className="site-asset-preview" src={form.site_favicon ? `/files/${form.site_favicon}` : '/favicon.svg'} alt="浏览器 favicon 预览" /></Field>
    </div>
    <Button type="submit"><Check size={16} />保存网站设置</Button>
  </form>
}
