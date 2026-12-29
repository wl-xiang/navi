import { useCallback, useLayoutEffect, useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Activity, Copy, ExternalLink, Eye, FolderInput, FolderPlus, Globe2, GripVertical, LoaderCircle, Lock, Menu, MoreHorizontal, Pencil, SquareArrowOutUpRight, Star, Trash2, TriangleAlert } from 'lucide-react'
import type { CardView, Group, Link, Visibility } from '../../types'
import { api } from '../../lib/api'
import { letterIconStyle } from '../../lib/color'
import { formatDate, highlightSegments, iconCharacter, latencyTone, letterColor } from '../../lib/links'
import { cardActionsLayout, type CardActionsLayout } from '../../lib/card-actions-layout'
import { useUI } from '../theme/UIProvider'
import { Badge } from '../../components/ui'
import { Dropdown, DropdownContent, DropdownItem, DropdownRadioGroup, DropdownRadioItem, DropdownSeparator, DropdownSub, DropdownSubContent, DropdownSubTrigger, DropdownTrigger } from '../../components/dropdown'

// LinkIcon 只需要图标相关字段，登录态完整卡片与公开页精简卡片共用。
type IconLink = Pick<Link, 'icon_source' | 'icon_key' | 'icon_url' | 'fetch_state' | 'title' | 'domain'>
export function LinkIcon({ link }: { link: IconLink }) {
  const fromTitle = link.icon_source === 'title'
  const character = iconCharacter(link)
  const { accent } = useUI()
  return <span className="site-icon">{link.icon_url ? <img src={link.icon_url} alt="" loading="lazy" draggable={false} /> : <span className={`letter-icon ${link.fetch_state === 'pending' ? 'fetching' : ''}`} style={letterIconStyle(letterColor(fromTitle ? link.title : link.domain), accent)}>{character}</span>}</span>
}
const visibilityName = { private: '私有', grouped: '分组可见', public: '公开' }
const visibilityIcon = { private: Lock, grouped: Eye, public: Globe2 }

type Props = { link: Link; view: CardView; groups: Group[]; query?: string; shared?: boolean; selected?: boolean; selectionMode?: boolean; draggable?: boolean; isDragging?: boolean; overlay?: boolean; testing?: boolean; dragAttributes?: Record<string, unknown>; dragListeners?: Record<string, unknown>; dragRef?: (node: HTMLElement | null) => void; style?: CSSProperties; onSelect: () => void; onEdit: () => void; onDelete: () => void; onPatch: (patch: { group_id?: number; visibility?: Visibility }) => void; onSaveShared?: (groupID: number) => void; onToggleFavorite: () => void; onTest: () => void }
export function LinkCard({ link, view, groups, query = '', shared, selected, selectionMode, draggable, isDragging, overlay, testing, dragAttributes, dragListeners, dragRef, style, onSelect, onEdit, onDelete, onPatch, onSaveShared, onToggleFavorite, onTest }: Props) {
  const { toast } = useUI()
  const [point, setPoint] = useState<{ x: number; y: number } | null>(null)
  const [contextOpen, setContextOpen] = useState(false)
  const [actionsLayout, setActionsLayout] = useState<CardActionsLayout>(() => cardActionsLayout(400, link.click_count))
  const pressTimer = useRef<number>(0)
  const cardRef = useRef<HTMLElement | null>(null)
  // 合并 dnd-kit 的节点引用与本组件的宽度测量引用；排序卡片传入的是稳定 setNodeRef。
  const setCardRef = useCallback((node: HTMLElement | null) => { cardRef.current = node; dragRef?.(node) }, [dragRef])
  useLayoutEffect(() => {
    const card = cardRef.current
    if (!card) return
    const update = () => {
      // offsetWidth 取布局宽度，不受入场动画 scale(.9) 和拖拽 transform 影响。
      const width = card.offsetWidth
      if (!width) return
      setActionsLayout(prev => {
        const next = cardActionsLayout(width, link.click_count)
        return prev.density === next.density && prev.countMode === next.countMode && prev.buttons === next.buttons ? prev : next
      })
    }
    update()
    if (typeof ResizeObserver === 'undefined') { window.addEventListener('resize', update); return () => window.removeEventListener('resize', update) }
    const observer = new ResizeObserver(update)
    observer.observe(card)
    return () => observer.disconnect()
  }, [link.click_count])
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
  const warningBadge: ReactNode = link.check_state !== 'unknown' && link.check_state !== 'ok' && <span title={`${link.check_state === 'not_found' ? '页面不存在' : '无法访问'} · ${formatDate(link.checked_at)}`}><Badge tone="danger"><TriangleAlert size={11} />{link.check_state === 'not_found' ? '页面不存在' : '无法访问'}</Badge></span>
  const checkTone = latencyTone(link)
  const latencyBadge: ReactNode = checkTone && checkTone !== 'failed' && <span title={`连接正常 · ${formatDate(link.checked_at)}`}><Badge tone={checkTone}><Activity size={11} />{link.latency_ms} ms</Badge></span>
  const checkBadge = warningBadge || latencyBadge
  const testButton = <button type="button" className="icon-button action-test" aria-label={`测试连接 ${link.title}`} title={testing ? '正在测试连接' : '测试连接'} disabled={testing} onClick={onTest}>{testing ? <LoaderCircle className="spin" size={16} /> : <Activity size={16} />}</button>
  const dragButton = draggable && <button type="button" className="icon-button drag-handle action-drag" aria-label={`拖动 ${link.title}`} {...dragAttributes} {...dragListeners}><GripVertical size={16} /></button>
  const favoriteIcon = <Star size={14} fill={link.favorite ? 'currentColor' : 'none'} />
  const menuItems = <>
    <DropdownItem icon={<SquareArrowOutUpRight size={14} />} onSelect={() => open()}>打开</DropdownItem>
    {link.alt_url && <DropdownItem icon={<ExternalLink size={14} />} onSelect={() => open(link.alt_url)}>打开备用网址</DropdownItem>}
    <DropdownItem icon={<Activity size={14} />} onSelect={() => onTest()}>测试连接</DropdownItem>
    <DropdownItem icon={favoriteIcon} onSelect={() => onToggleFavorite()}>{link.favorite ? '取消收藏' : '收藏'}</DropdownItem>
    {shared ? <><DropdownSeparator /><DropdownSub><DropdownSubTrigger icon={<FolderPlus size={14} />}>添加到我的分组</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value="" onValueChange={value => onSaveShared?.(Number(value))}>{groups.map(group => <DropdownRadioItem key={group.id} value={String(group.id)}>{group.name}</DropdownRadioItem>)}</DropdownRadioGroup></DropdownSubContent></DropdownSub></> : <>
      <DropdownSeparator />
      <DropdownItem icon={<Pencil size={14} />} onSelect={() => onEdit()}>编辑</DropdownItem>
      <DropdownItem icon={<Copy size={14} />} onSelect={() => void copy()}>复制网址</DropdownItem>
      <DropdownSeparator />
      <DropdownSub><DropdownSubTrigger icon={<FolderInput size={14} />}>移动到分组</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value="" onValueChange={value => onPatch({ group_id: Number(value) })}>{groups.filter(group => group.id !== link.group_id).length === 0 ? <DropdownItem disabled>没有其他分组</DropdownItem> : groups.filter(group => group.id !== link.group_id).map(group => <DropdownRadioItem key={group.id} value={String(group.id)}>{group.name}</DropdownRadioItem>)}</DropdownRadioGroup></DropdownSubContent></DropdownSub>
      <DropdownSub><DropdownSubTrigger icon={<Eye size={14} />}>可见范围</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value={link.visibility} onValueChange={value => onPatch({ visibility: value as Visibility })}><DropdownRadioItem value="private">私有</DropdownRadioItem><DropdownRadioItem value="grouped" disabled={groups.find(group => group.id === link.group_id)?.name === '未分组'}>分组可见</DropdownRadioItem><DropdownRadioItem value="public">公开</DropdownRadioItem></DropdownRadioGroup></DropdownSubContent></DropdownSub>
      <DropdownSeparator />
      <DropdownItem className="danger" icon={<Trash2 size={14} />} onSelect={() => onDelete()}>删除</DropdownItem>
    </>}
  </>
  const favoriteButton = <button type="button" className={`icon-button favorite-button action-favorite ${link.favorite ? 'active' : ''}`} aria-label={link.favorite ? `取消收藏 ${link.title}` : `收藏 ${link.title}`} aria-pressed={!!link.favorite} title={link.favorite ? '取消收藏' : '收藏'} onClick={onToggleFavorite}><Star size={16} fill={link.favorite ? 'currentColor' : 'none'} /></button>
  // 简洁视图右侧只常驻拖动、编辑（共享卡片为添加到我的分组）和汉堡菜单，其余操作收进菜单。
  const actions = <div className="card-actions">{dragButton}{testButton}{favoriteButton}{shared ? <Dropdown><DropdownTrigger asChild><button type="button" className="icon-button action-primary" aria-label="添加到我的分组" title="添加到我的分组"><FolderPlus size={16} /></button></DropdownTrigger><DropdownContent align="end">{menuItems}</DropdownContent></Dropdown> : <button type="button" className="icon-button action-primary" aria-label="编辑" title="编辑" onClick={onEdit}><Pencil size={16} /></button>}<button type="button" className="icon-button action-copy" aria-label="复制网址" onClick={() => void copy()}><Copy size={16} /></button>{!shared && <button type="button" className="icon-button action-delete" aria-label="删除" onClick={() => onDelete()}><Trash2 size={16} /></button>}<span className="spacer" />{link.click_count > 0 && <small className="open-count" title={`已打开 ${link.click_count} 次`} aria-label={`已打开 ${link.click_count} 次`}><span className="open-count-num">{link.click_count}</span><span className="open-count-label" aria-hidden="true">次打开</span></small>}<Dropdown><DropdownTrigger asChild><button type="button" className="icon-button action-more" aria-label={`更多操作：${link.title}`} title="更多操作">{view === 'compact' ? <Menu size={16} /> : <MoreHorizontal size={16} />}</button></DropdownTrigger><DropdownContent align="end">{menuItems}</DropdownContent></Dropdown></div>
  const tooltip = view === 'list' ? `${link.url}${link.remark ? `\n${link.remark}` : ''}` : undefined
  return <article ref={setCardRef} style={style} data-action-density={actionsLayout.density} data-count-mode={actionsLayout.countMode} data-action-buttons={actionsLayout.buttons} className={`link-card ${view} ${link.favorite ? 'favorited' : ''} ${selected ? 'selected' : ''} ${draggable ? 'draggable' : ''} ${isDragging ? 'dragging' : ''} ${overlay ? 'drag-overlay-card' : ''}`} data-link-id={link.id} onContextMenu={context} onTouchStart={event => { if ((event.target as HTMLElement).closest('.drag-handle')) return; pressTimer.current = window.setTimeout(longPress, 600) }} onTouchEnd={() => clearTimeout(pressTimer.current)} onTouchMove={() => clearTimeout(pressTimer.current)}>
    {selectionMode && <input className="selection-check" type="checkbox" checked={selected} onChange={onSelect} aria-label={`选择 ${link.title}`} onClick={event => event.stopPropagation()} />}
    <a className="card-main" href={overlay ? undefined : link.url} target="_blank" rel="noopener noreferrer" onClick={mainClick} onAuxClick={mainAuxClick} title={tooltip} role={selectionMode ? 'checkbox' : undefined} aria-checked={selectionMode ? !!selected : undefined}>
      {view === 'detail' && <>
        <span className="link-heading">
          <LinkIcon link={link} />
          <span className="link-title">
            <strong>{titleNode}</strong>
            <span className="link-meta">
              <span className="host-chip"><Globe2 size={11} /><span>{hostLabel}</span></span>
              {visibilityBadge}
              {checkBadge}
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
        {checkBadge}
        <ExternalLink size={15} className="open-hint" />
      </>}
      {view === 'list' && <>
        <LinkIcon link={link} />
        <span className="link-title"><strong>{titleNode}</strong></span>
        <span className="list-host">{hostLabel}</span>
        <span className="list-meta">{visibilityBadge}{checkBadge}</span>
        <ExternalLink size={14} className="open-hint" />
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