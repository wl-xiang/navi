import { useEffect, useState } from 'react'
import { Check, Flame, Image, Moon, Palette, SlidersHorizontal, Trash2 } from 'lucide-react'
import { api } from '../../../lib/api'
import { normalizePreferences } from '../../../lib/preferences'
import { accentOptions, type Preferences, type User } from '../../../types'
import { Button, Input } from '../../../components/ui'
import { Select } from '../../../components/dropdown'
import { useUI } from '../../theme/UIProvider'

// AppearancePanel 主题、强调色、圆角与背景图。
export function AppearancePanel({ user, onPreferences }: { user: User; onPreferences: (prefs: Preferences) => Promise<void> }) {
  const { theme, setTheme, accent, setAccent, setRadius, toast } = useUI()
  const prefs = normalizePreferences(user.preferences)
  const [radiusDraft, setRadiusDraft] = useState(prefs.radius), [savingRadius, setSavingRadius] = useState(false)
  useEffect(() => { setRadiusDraft(prefs.radius); setRadius(prefs.radius) }, [prefs.radius, setRadius])
  const saveRadius = async () => {
    setSavingRadius(true)
    try {
      await onPreferences({ ...prefs, radius: radiusDraft })
      toast('全局圆角已应用')
    } catch (error) {
      toast(error instanceof Error ? error.message : '保存失败', 'error')
    } finally {
      setSavingRadius(false)
    }
  }
  const uploadBackground = async (file?: File) => {
    if (!file) return
    try {
      const result = await api.upload<{ key: string }>('/api/files', file)
      await onPreferences({ ...prefs, background: result.key })
      toast('背景图已更新')
    } catch (error) {
      toast(error instanceof Error ? error.message : '上传失败', 'error')
    }
  }
  return <div className="settings-section">
    <div className="setting-row">
      <div><h4><Moon size={17} />深色模式</h4><p>主题选择只保存在当前浏览器。</p></div>
      <Select value={theme} onValueChange={value => setTheme(value as typeof theme)} style={{ width: 150 }} options={[{ value: 'system', label: '跟随系统' }, { value: 'light', label: '浅色' }, { value: 'dark', label: '深色' }]} />
    </div>
    <div className="setting-row accent-row">
      <div><h4><Palette size={17} />主题色</h4><p>12 款高饱和主题色，按钮、背景光斑与图标统一跟随。</p></div>
      <div className="accent-options">{accentOptions.map(({ value, label }) => <button type="button" key={value} aria-label={label} title={label} data-color={value} className={`accent-dot ${accent === value ? 'active' : ''}`} onClick={async () => { setAccent(value); await onPreferences({ ...prefs, accent: value }) }}>{accent === value && <Check size={16} color="white" />}</button>)}</div>
    </div>
    <div className="setting-row radius-setting">
      <div><h4><SlidersHorizontal size={17} />全局圆角</h4><p>拖动即可预览，应用后同步到账号偏好。</p></div>
      <div className="radius-editor">
        <div className="radius-preview" aria-hidden="true"><span><i /></span></div>
        <label htmlFor="radius-range"><span>基础圆角 <strong>{radiusDraft}px</strong></span><input id="radius-range" type="range" min="8" max="24" step="1" value={radiusDraft} onChange={event => { const value = Number(event.target.value); setRadiusDraft(value); setRadius(value) }} /></label>
        <Button loading={savingRadius} disabled={radiusDraft === prefs.radius} onClick={() => void saveRadius()}><Check size={15} />应用圆角</Button>
      </div>
    </div>
    <div className="setting-row">
      <div><h4><Image size={17} />自定义背景图</h4><p>图片保存在服务器本地，最大 5 MB。</p></div>
      <div className="inline"><Input type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" onChange={event => void uploadBackground(event.target.files?.[0])} /><Button variant="ghost" disabled={!prefs.background} onClick={() => void onPreferences({ ...prefs, background: '' })}>恢复默认</Button></div>
    </div>
    <div className="setting-row">
      <div><label htmlFor="pref-frequent"><h4><Flame size={17} />常用板块</h4></label><p>显示打开次数最多的 8 张卡片。</p></div>
      <input id="pref-frequent" type="checkbox" checked={prefs.show_frequent} onChange={event => void onPreferences({ ...prefs, show_frequent: event.target.checked })} />
    </div>
    <div className="setting-row">
      <div><label htmlFor="pref-confirm-delete"><h4><Trash2 size={17} />删除时弹出确认弹窗</h4></label><p>开启后，每次点击删除按钮都会先弹出确认弹窗；关闭后直接移入回收站。</p></div>
      <input id="pref-confirm-delete" type="checkbox" checked={prefs.confirm_delete} onChange={event => void onPreferences({ ...prefs, confirm_delete: event.target.checked })} />
    </div>
  </div>
}
