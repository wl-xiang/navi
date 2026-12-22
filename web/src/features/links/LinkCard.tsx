import { useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Copy, ExternalLink, Eye, FolderInput, Globe2, GripVertical, Lock, MoreHorizontal, Pencil, Save, SquareArrowOutUpRight, Trash2, TriangleAlert } from 'lucide-react'
import type { CardView, Group, Link, Visibility } from '../../types'
import { api } from '../../lib/api'
import { formatDate, highlightSegments, iconCharacter, letterColor } from '../../lib/links'
import { useUI } from '../theme/UIProvider'
import { Badge } from '../../components/ui'
import { Dropdown, DropdownContent, DropdownItem, DropdownRadioGroup, DropdownRadioItem, DropdownSeparator, DropdownSub, DropdownSubContent, DropdownSubTrigger, DropdownTrigger } from '../../components/dropdown'

// LinkIcon 只需要图标相关字段，登录态完整卡片与公开页精简卡片共用。
type IconLink = Pick<Link, 'icon_source' | 'icon_key' | 'icon_url' | 'fetch_state' | 'title' | 'domain'>
export function LinkIcon({ link }: { link: IconLink }) {
  const fromTitle = link.icon_source === 'title'
  const character = iconCharacter(link)
  return <span className="site-icon">{link.icon_url ? <img src={link.icon_url} alt="" loading="lazy" draggable={false} /> : <span className={`letter-icon ${link.fetch_state === 'pending' ? 'fetching' : ''}`} style={{ '--letter-hue': letterColor(fromTitle ? link.title : link.domain) } as CSSProperties}>{character}</span>}</span>
}
const visibilityName = { private: '私有', grouped: '分组可见', public: '公开' }
const visibilityIcon = { private: Lock, grouped: Eye, public: Globe2 }

type Props = { link: Link; view: CardView; groups: Group[]; query?: string; shared?: boolean; selected?: boolean; selectionMode?: boolean; draggable?: boolean; isDragging?: boolean; overlay?: boolean; dragAttributes?: Record<string, unknown>; dragListeners?: Record<string, unknown>; dragRef?: (node: HTMLElement | null) => void; style?: CSSProperties; onSelect: () => void; onEdit: () => void; onDelete: () => void; onPatch: (patch: { group_id?: number; visibility?: Visibility }) => void; onSaveShared?: (groupID: number) => void }
export function LinkCard({ link, view, groups, query = '', shared, selected, selectionMode, draggable, isDragging, overlay, dragAttributes, dragListeners, dragRef, style, onSelect, onEdit, onDelete, onPatch, onSaveShared }: Props) {
  const { toast } = useUI()
  const [point, setPoint] = useState<{ x: number; y: number } | null>(null)
  const [contextOpen, setContextOpen] = useState(false)
  const pressTimer = useRef<number>(0)
  const recordVisit = () => { if (!overlay) void api.post(`/api/links/${link.id}/visit`).catch(() => undefined) }
  const open = (url = link.url) => { window.open(url, '_blank', 'noopener,noreferrer'); recordVisit() }
  const copy = async () => { try { await navigator.clipboard.writeText(link.url); toast('已复制完整网址') } catch { toast('复制失败，请手动复制', 'error') } }
  // 主交互是原生链接：中键、Ctrl/Cmd 点击交给浏览器新开标签页，不再被劫持成多选；只有批量选择模式才拦截点击。
  const mainClick = (event: MouseEvent<HTMLAnchorElement>) => {
    if (selectionMode) { event.preventDefault(); onSelect(); return }
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
    recordVisit()
  }
  const mainAuxClick = (event: MouseEvent<HTMLAnchorElement>) => { if (event.button === 1 && !selectionMode) recordVisit() }
  const context = (event: MouseEvent) => { event.preventDefault(); setPoint({ x: event.clientX, y: event.clientY }); setContextOpen(true) }
  const longPress = () => { setPoint({ x: 12, y: 120 }); setContextOpen(true) }
  const defaultPort = link.url.startsWith('https://') ? '443' : link.url.startsWith('http://') ? '80' : ''
  const hostLabel = link.port && link.port !== defaultPort ? `${link.host}:${link.port}` : link.host
  const titleSegments = highlightSegments(link.title, query)
  const titleNode = titleSegments.map((segment, index) => segment.hit ? <mark className="hit" key={index}>{segment.text}</mark> : <span key={index}>{segment.text}</span>)
  const VisibilityIcon = visibilityIcon[link.visibility]
  const visibilityBadge = <Badge><VisibilityIcon size={11} />{visibilityName[link.visibility]}</Badge>
  const warningBadge: ReactNode = link.check_state !== 'unknown' && link.check_state !== 'ok' && <span title={`${link.check_state === 'not_found' ? '页面不存在' : '无法访问'} · ${formatDate(link.checked_at)}`}><Badge tone="warning"><TriangleAlert size={11} />{link.check_state === 'not_found' ? '页面不存在' : '无法访问'}</Badge></span>
  const dragButton = draggable && <button type="button" className={`icon-button drag-handle ${view === 'icon' ? 'icon-drag-handle' : ''}`} aria-label={`拖动 ${link.title}`} {...dragAttributes} {...dragListeners}><GripVertical size={16} /></button>
  const menuItems = <>
    <DropdownItem icon={<SquareArrowOutUpRight size={14} />} onSelect={() => open()}>打开</DropdownItem>
    {link.alt_url && <DropdownItem icon={<ExternalLink size={14} />} onSelect={() => open(link.alt_url)}>打开备用网址</DropdownItem>}
    {shared ? <><DropdownSeparator /><DropdownSub><DropdownSubTrigger icon={<Save size={14} />}>收藏到我的导航</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value="" onValueChange={value => onSaveShared?.(Number(value))}>{groups.map(group => <DropdownRadioItem key={group.id} value={String(group.id)}>{group.name}</DropdownRadioItem>)}</DropdownRadioGroup></DropdownSubContent></DropdownSub></> : <>
      <DropdownItem icon={<Pencil size={14} />} onSelect={() => onEdit()}>编辑</DropdownItem>
      <DropdownItem icon={<Copy size={14} />} onSelect={() => void copy()}>复制网址</DropdownItem>
      <DropdownSeparator />
      <DropdownSub><DropdownSubTrigger icon={<FolderInput size={14} />}>移动到分组</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value="" onValueChange={value => onPatch({ group_id: Number(value) })}>{groups.filter(group => group.id !== link.group_id).length === 0 ? <DropdownItem disabled>没有其他分组</DropdownItem> : groups.filter(group => group.id !== link.group_id).map(group => <DropdownRadioItem key={group.id} value={String(group.id)}>{group.name}</DropdownRadioItem>)}</DropdownRadioGroup></DropdownSubContent></DropdownSub>
      <DropdownSub><DropdownSubTrigger icon={<Eye size={14} />}>可见范围</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value={link.visibility} onValueChange={value => onPatch({ visibility: value as Visibility })}><DropdownRadioItem value="private">私有</DropdownRadioItem><DropdownRadioItem value="grouped" disabled={groups.find(group => group.id === link.group_id)?.name === '未分组'}>分组可见</DropdownRadioItem><DropdownRadioItem value="public">公开</DropdownRadioItem></DropdownRadioGroup></DropdownSubContent></DropdownSub>
      <DropdownSeparator />
      <DropdownItem className="danger" icon={<Trash2 size={14} />} onSelect={() => onDelete()}>删除</DropdownItem>
    </>}
  </>
  const actions = <div className="card-actions">{dragButton}{shared ? <Dropdown><DropdownTrigger asChild><button type="button" className="icon-button" aria-label="收藏到我的导航"><Save size={16} /></button></DropdownTrigger><DropdownContent align="end">{menuItems}</DropdownContent></Dropdown> : <button type="button" className="icon-button" aria-label="编辑" onClick={onEdit}><Pencil size={16} /></button>}<button type="button" className="icon-button" aria-label="复制网址" onClick={() => void copy()}><Copy size={16} /></button>{!shared && <button type="button" className="icon-button" aria-label="删除" onClick={onDelete}><Trash2 size={16} /></button>}<span className="spacer" />{link.click_count > 0 && <small>{link.click_count} 次打开</small>}<Dropdown><DropdownTrigger asChild><button type="button" className="icon-button" aria-label={`更多操作：${link.title}`}><MoreHorizontal size={16} /></button></DropdownTrigger><DropdownContent align="end">{menuItems}</DropdownContent></Dropdown></div>
  const tooltip = view === 'icon' || view === 'list' ? `${link.url}${link.remark ? `\n${link.remark}` : ''}` : undefined
  return <article ref={dragRef} style={style} className={`link-card ${view} ${selected ? 'selected' : ''} ${draggable ? 'draggable' : ''} ${isDragging ? 'dragging' : ''} ${overlay ? 'drag-overlay-card' : ''}`} data-link-id={link.id} onContextMenu={context} onTouchStart={event => { if ((event.target as HTMLElement).closest('.drag-handle')) return; pressTimer.current = window.setTimeout(longPress, 600) }} onTouchEnd={() => clearTimeout(pressTimer.current)} onTouchMove={() => clearTimeout(pressTimer.current)}>
    {selectionMode && <input className="selection-check" type="checkbox" checked={selected} onChange={onSelect} aria-label={`选择 ${link.title}`} onClick={event => event.stopPropagation()} />}
    {view === 'icon' && dragButton}
    <a className="card-main" href={overlay ? undefined : link.url} target="_blank" rel="noopener noreferrer" onClick={mainClick} onAuxClick={mainAuxClick} title={tooltip} role={selectionMode ? 'checkbox' : undefined} aria-checked={selectionMode ? !!selected : undefined}>
      {view === 'detail' && <>
        <span className="link-heading">
          <LinkIcon link={link} />
          <span className="link-title">
            <strong>{titleNode}</strong>
            <span className="link-meta">
              <span className="host-chip"><Globe2 size={11} /><span>{hostLabel}</span></span>
              {visibilityBadge}
              {warningBadge}
            </span>
          </span>
          <ExternalLink size={16} className="open-hint" />
        </span>
        <span className="full-url">{link.url}</span>
        {link.remark && <span className="remark">{link.remark}</span>}
      </>}
      {view === 'compact' && <>
        <LinkIcon link={link} />
        <span className="link-title"><strong>{titleNode}</strong><span className="link-sub">{hostLabel}</span></span>
        {warningBadge}
        <ExternalLink size={15} className="open-hint" />
      </>}
      {view === 'list' && <>
        <LinkIcon link={link} />
        <span className="link-title"><strong>{titleNode}</strong></span>
        <span className="list-host">{hostLabel}</span>
        <span className="list-meta">{visibilityBadge}{warningBadge}</span>
        <ExternalLink size={14} className="open-hint" />
      </>}
      {view === 'icon' && <>
        <LinkIcon link={link} />
        <span className="link-title"><strong>{titleNode}</strong></span>
        {warningBadge}
      </>}
    </a>
    {actions}
    <Dropdown open={contextOpen} onOpenChange={next => { setContextOpen(next); if (!next) setPoint(null) }}>
      {point && createPortal(<DropdownTrigger asChild><button type="button" className="dropdown-anchor" style={{ left: point.x, top: point.y }} tabIndex={-1} aria-hidden="true" /></DropdownTrigger>, document.body)}
      <DropdownContent side="bottom" align="start" sideOffset={0} collisionPadding={8}>{menuItems}</DropdownContent>
    </Dropdown>
  </article>
}

export function SortableLinkCard(props: Omit<Props, 'dragAttributes' | 'dragListeners' | 'dragRef' | 'style' | 'isDragging'> & { disabled?: boolean }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: `link-${props.link.id}`, data: { type: 'link', link: props.link, groupID: props.link.group_id }, disabled: props.disabled })
  return <LinkCard {...props} draggable={!props.disabled} isDragging={isDragging} dragRef={setNodeRef} dragAttributes={attributes as unknown as Record<string, unknown>} dragListeners={listeners as unknown as Record<string, unknown>} style={{ transform: CSS.Transform.toString(transform), transition: isDragging ? 'none' : transition, zIndex: isDragging ? 30 : undefined, willChange: isDragging ? 'transform' : undefined }} />
}