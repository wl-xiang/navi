import { useEffect, useRef, useState, type CSSProperties, type MouseEvent } from 'react'
import { createPortal } from 'react-dom'
import { useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Copy, ExternalLink, Eye, FolderInput, Globe2, GripVertical, Lock, MoreHorizontal, Network, Pencil, Save, SquareArrowOutUpRight, Trash2, TriangleAlert } from 'lucide-react'
import type { CardView, Group, Link, Visibility } from '../../types'
import { api } from '../../lib/api'
import { formatDate, iconCharacter, letterColor } from '../../lib/links'
import { useUI } from '../theme/UIProvider'
import { Badge, Select } from '../../components/ui'

export function LinkIcon({ link }: { link: Link }) {
  const fromTitle = link.icon_source === 'title'
  const character = iconCharacter(link)
  return <span className="site-icon">{link.icon_url ? <img src={link.icon_url} alt="" loading="lazy" draggable={false} /> : <span className={`letter-icon ${link.fetch_state === 'pending' ? 'fetching' : ''}`} style={{ '--letter-hue': letterColor(fromTitle ? link.title : link.domain) } as CSSProperties}>{character}</span>}</span>
}
const visibilityName = { private: '私有', grouped: '分组可见', public: '公开' }

type Props = { link: Link; view: CardView; groups: Group[]; shared?: boolean; selected?: boolean; selectionMode?: boolean; draggable?: boolean; isDragging?: boolean; overlay?: boolean; dragAttributes?: Record<string, unknown>; dragListeners?: Record<string, unknown>; dragRef?: (node: HTMLElement | null) => void; style?: CSSProperties; onSelect: () => void; onEdit: () => void; onDelete: () => void; onPatch: (patch: { group_id?: number; visibility?: Visibility }) => void; onSaveShared?: (groupID: number) => void }
export function LinkCard({ link, view, groups, shared, selected, selectionMode, draggable, isDragging, overlay, dragAttributes, dragListeners, dragRef, style, onSelect, onEdit, onDelete, onPatch, onSaveShared }: Props) {
  const { toast } = useUI()
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const menuButtonRef = useRef<HTMLButtonElement>(null)
  const pressTimer = useRef<number>(0)
  useEffect(() => { if (!menu) return; const close = (event: PointerEvent) => { if (!menuRef.current?.contains(event.target as Node)) setMenu(null) }; const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') { setMenu(null); menuButtonRef.current?.focus() } }; window.addEventListener('pointerdown', close); window.addEventListener('keydown', escape); return () => { window.removeEventListener('pointerdown', close); window.removeEventListener('keydown', escape) } }, [menu])
  const open = (url = link.url) => { window.open(url, '_blank', 'noopener,noreferrer'); void api.post(`/api/links/${link.id}/visit`).catch(() => undefined) }
  const copy = async () => { try { await navigator.clipboard.writeText(link.url); toast('已复制完整网址'); setMenu(null) } catch { toast('复制失败，请手动复制', 'error') } }
  const click = (event: MouseEvent) => { if (selectionMode || event.ctrlKey || event.metaKey) { event.preventDefault(); onSelect() } else open() }
  const context = (event: MouseEvent) => { event.preventDefault(); const height = Math.min(340, innerHeight * .7); setMenu({ x: Math.max(8, Math.min(event.clientX, innerWidth - 240)), y: Math.max(8, Math.min(event.clientY, innerHeight - height - 8)) }) }
  const openMenu = (event: MouseEvent<HTMLButtonElement>) => { event.preventDefault(); event.stopPropagation(); const rect = event.currentTarget.getBoundingClientRect(); const height = Math.min(340, innerHeight * .7); const y = rect.bottom + height + 14 <= innerHeight ? rect.bottom + 6 : Math.max(8, Math.min(rect.top - height - 6, innerHeight - height - 8)); setMenu({ x: Math.max(8, Math.min(rect.right - 230, innerWidth - 240)), y }) }
  const dragButton = draggable && <button type="button" className={`icon-button drag-handle ${view === 'icon' ? 'icon-drag-handle' : ''}`} aria-label={`拖动 ${link.title}`} {...dragAttributes} {...dragListeners}><GripVertical size={16} /></button>
  return <article ref={dragRef} style={style} className={`link-card ${view} ${selected ? 'selected' : ''} ${draggable ? 'draggable' : ''} ${isDragging ? 'dragging' : ''} ${overlay ? 'drag-overlay-card' : ''}`} data-link-id={link.id} onContextMenu={context} onTouchStart={event => { if ((event.target as HTMLElement).closest('.drag-handle')) return; pressTimer.current = window.setTimeout(() => setMenu({ x: 12, y: 120 }), 600) }} onTouchEnd={() => clearTimeout(pressTimer.current)} onTouchMove={() => clearTimeout(pressTimer.current)}>
    {selectionMode && <input className="selection-check" type="checkbox" checked={selected} onChange={onSelect} aria-label={`选择 ${link.title}`} onClick={event => event.stopPropagation()} />}
    {view === 'icon' && dragButton}
    <button type="button" className="card-main" onClick={click} title={view === 'icon' ? `${link.url}${link.remark ? `\n${link.remark}` : ''}` : undefined}>
      <span className="link-heading"><LinkIcon link={link} /><span className="link-title"><strong>{link.title}</strong><span><Badge>{link.visibility === 'private' ? <Lock size={11} /> : link.visibility === 'public' ? <Globe2 size={11} /> : <Eye size={11} />}{visibilityName[link.visibility]}</Badge>{link.check_state !== 'unknown' && link.check_state !== 'ok' && <span title={`${link.check_state === 'not_found' ? '页面不存在' : '无法访问'} · ${formatDate(link.checked_at)}`}><Badge tone="warning"><TriangleAlert size={11} />{link.check_state === 'not_found' ? '页面不存在' : '无法访问'}</Badge></span>}</span></span><ExternalLink size={16} /></span>
      {view !== 'icon' && <span className="full-url">{link.url}</span>}
      {view === 'detail' && <><span className="source-tags"><Badge><Globe2 size={11} />顶级网址 {link.origin}</Badge><Badge><Network size={11} />域名 {link.domain}</Badge><Badge><Network size={11} />端口 {link.port}</Badge></span>{link.remark && <span className="remark">{link.remark}</span>}</>}
    </button>
    {view !== 'icon' && <div className="card-actions">{dragButton}{shared ? <button type="button" className="icon-button" aria-label="收藏到我的导航" onClick={openMenu}><Save size={16} /></button> : <button type="button" className="icon-button" aria-label="编辑" onClick={onEdit}><Pencil size={16} /></button>}<button type="button" className="icon-button" aria-label="复制网址" onClick={() => void copy()}><Copy size={16} /></button>{!shared && <button type="button" className="icon-button" aria-label="删除" onClick={onDelete}><Trash2 size={16} /></button>}<span className="spacer" />{link.click_count > 0 && <small>{link.click_count} 次打开</small>}<button ref={menuButtonRef} type="button" className="icon-button" aria-label={`更多操作：${link.title}`} aria-expanded={!!menu} onClick={openMenu}><MoreHorizontal size={16} /></button></div>}
    {menu && createPortal(<div ref={menuRef} className="context-menu card-context-menu" style={{ left: menu.x, top: menu.y }} role="menu" aria-label={`${link.title} 操作`} onPointerDown={event => event.stopPropagation()} onClick={event => event.stopPropagation()}>
      <button type="button" role="menuitem" onClick={() => { open(); setMenu(null) }}><SquareArrowOutUpRight size={14} />打开</button>
      {link.alt_url && <button type="button" role="menuitem" onClick={() => { open(link.alt_url); setMenu(null) }}><ExternalLink size={14} />打开备用网址</button>}
      {shared ? <><hr /><label className="menu-select"><span><Save size={14} />收藏到我的导航</span><Select value="" onChange={event => { if (event.target.value) onSaveShared?.(Number(event.target.value)); setMenu(null) }}><option value="">选择我的分组</option>{groups.map(group => <option key={group.id} value={group.id}>{group.name}</option>)}</Select></label></> : <>
        <button type="button" role="menuitem" onClick={() => { onEdit(); setMenu(null) }}><Pencil size={14} />编辑</button><button type="button" role="menuitem" onClick={() => void copy()}><Copy size={14} />复制网址</button><hr />
        <label className="menu-select"><span><FolderInput size={14} />移动到分组</span><Select value="" onChange={event => { if (event.target.value) onPatch({ group_id: Number(event.target.value) }); setMenu(null) }}><option value="">选择分组</option>{groups.filter(group => group.id !== link.group_id).map(group => <option key={group.id} value={group.id}>{group.name}</option>)}</Select></label>
        <label className="menu-select"><span><Eye size={14} />可见范围</span><Select value={link.visibility} onChange={event => { onPatch({ visibility: event.target.value as Visibility }); setMenu(null) }}><option value="private">私有</option><option value="grouped" disabled={groups.find(group => group.id === link.group_id)?.name === '未分组'}>分组可见</option><option value="public">公开</option></Select></label><hr />
        <button type="button" role="menuitem" className="danger-text" onClick={() => { onDelete(); setMenu(null) }}><Trash2 size={14} />删除</button>
      </>}
    </div>, document.body)}
  </article>
}

export function SortableLinkCard(props: Omit<Props, 'dragAttributes' | 'dragListeners' | 'dragRef' | 'style' | 'isDragging'> & { disabled?: boolean }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: `link-${props.link.id}`, data: { type: 'link', link: props.link, groupID: props.link.group_id }, disabled: props.disabled })
  return <LinkCard {...props} draggable={!props.disabled} isDragging={isDragging} dragRef={setNodeRef} dragAttributes={attributes as unknown as Record<string, unknown>} dragListeners={listeners as unknown as Record<string, unknown>} style={{ transform: CSS.Transform.toString(transform), transition: isDragging ? 'none' : transition, zIndex: isDragging ? 30 : undefined, willChange: isDragging ? 'transform' : undefined }} />
}
