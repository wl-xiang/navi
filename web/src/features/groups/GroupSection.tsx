import { type CSSProperties } from 'react'
import { useDroppable } from '@dnd-kit/core'
import { rectSortingStrategy, SortableContext, useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Activity, ArrowDownUp, CheckSquare, ChevronDown, ChevronRight, Columns3, EyeOff, Folder, FolderOpen, FolderPlus, FolderTree, GripVertical, Inbox, Link2, LoaderCircle, MoreHorizontal, Pencil, Trash2, UserPlus } from 'lucide-react'
import type { CardView, Group, Link, Visibility } from '../../types'
import { sortLinks } from '../../lib/links'
import { nestedRadius } from '../../lib/radius'
import { EmptyState } from '../../components/ui'
import { Dropdown, DropdownContent, DropdownItem, DropdownRadioGroup, DropdownRadioItem, DropdownSeparator, DropdownSub, DropdownSubContent, DropdownSubTrigger, DropdownTrigger } from '../../components/dropdown'
import { LinkCard, SortableLinkCard } from '../links/LinkCard'
import { useUI } from '../theme/UIProvider'

export type GroupActions = { onEditGroup: (group: Group) => void; onDeleteGroup: (group: Group) => void; onAddChild: (group: Group) => void; onMembers: (group: Group) => void; onPatchGroup: (group: Group, patch: { columns?: number; sort_mode?: string }) => void; onNewLink: (groupID: number) => void; onEditLink: (link: Link) => void; onDeleteLink: (link: Link) => void; onPatchLink: (link: Link, patch: { group_id?: number; visibility?: Visibility }) => void; onSaveShared: (link: Link, groupID: number) => void; onToggleFavorite: (link: Link) => void; onHideShared: (group: Group) => void; onProbeLinks: (ids: number[]) => void }
type Props = { group: Group; links: Link[]; groups: Group[]; view: CardView; isCollapsed: (id: number) => boolean; filtering: boolean; selected: Set<number>; selectionMode: boolean; probing: Set<number>; shared?: boolean; query?: string; onToggle: (id: number) => void; onSelect: (id: number) => void; onSelectMode: () => void; actions: GroupActions }

export function GroupSection({ group, links, groups, view, isCollapsed, filtering, selected, selectionMode, probing, shared, query = '', onToggle, onSelect, onSelectMode, actions }: Props) {
  const { setNodeRef: setDropRef, isOver } = useDroppable({ id: `group-drop-${group.id}`, data: { type: 'group-drop', groupID: group.id }, disabled: shared })
  const sortable = useSortable({ id: `group-sort-${group.id}`, data: { type: 'group', group, parentID: group.parent_id }, disabled: shared || group.name === '未分组' })
  const { radius } = useUI()
  const collapsed = isCollapsed(group.id)
  const ownLinks = sortLinks(links.filter(link => link.group_id === group.id), group.sort_mode)
  const probingGroup = ownLinks.some(link => probing.has(link.id))
  const disabled = filtering || shared || group.sort_mode !== 'manual' || selectionMode
  // 嵌套圆角按公式计算：外圆角 R、描边 1 + 内间距 d、子组件独立圆角 B；窄屏分组内边距收敛到 12，单独保留一组值。
  // 根分组 R=1.25×radius（桌面 d=17、窄屏 d=13），子分组 R=radius（d=13）；卡片、图标、操作按钮与分组头控件逐层嵌套。
  const outerRadius = group.parent_id ? radius : radius * 1.25
  const wideGap = group.parent_id ? 13 : 17
  const narrowGap = 13
  const cardWide = nestedRadius(outerRadius, radius, wideGap)
  const cardNarrow = nestedRadius(outerRadius, radius, narrowGap)
  const nestedVars = (width: string, card: number, gap: number) => ({
    [`--radius-nested-${width}`]: `${card}px`,
    [`--radius-card-icon-${width}`]: `${nestedRadius(card, radius * 0.45, 14, 40)}px`,
    [`--radius-card-action-${width}`]: `${nestedRadius(card, radius * 0.625, 7)}px`,
    [`--radius-group-control-${width}`]: `${nestedRadius(outerRadius, radius * 0.625, gap)}px`,
  })
  const sectionStyle = { ...nestedVars('wide', cardWide, wideGap), ...nestedVars('narrow', cardNarrow, narrowGap), transform: CSS.Transform.toString(sortable.transform), transition: sortable.transition, outline: isOver ? '2px solid var(--primary)' : undefined } as CSSProperties
  const gridStyle = { ...(view !== 'list' && group.columns >= 2 ? { '--group-columns': group.columns } : {}) } as CSSProperties
  const groupIcon = group.name === '未分组' ? <Inbox size={19} /> : group.parent_id ? <Folder size={17} /> : <FolderTree size={19} />
  // 共享分组里的卡片不能编辑或拖动，但可以勾选后批量添加到自己的分组。
  const renderCards = ownLinks.map(link => disabled ? <LinkCard key={link.id} link={link} view={view} groups={groups} query={query} shared={shared} selected={selected.has(link.id)} selectionMode={selectionMode} testing={probing.has(link.id)} onTest={() => actions.onProbeLinks([link.id])} onSelect={() => onSelect(link.id)} onEdit={() => actions.onEditLink(link)} onDelete={() => actions.onDeleteLink(link)} onPatch={patch => actions.onPatchLink(link, patch)} onSaveShared={groupID => actions.onSaveShared(link, groupID)} onToggleFavorite={() => actions.onToggleFavorite(link)} /> : <SortableLinkCard key={link.id} link={link} view={view} groups={groups} query={query} shared={shared} selected={selected.has(link.id)} selectionMode={selectionMode} testing={probing.has(link.id)} onTest={() => actions.onProbeLinks([link.id])} onSelect={() => onSelect(link.id)} onEdit={() => actions.onEditLink(link)} onDelete={() => actions.onDeleteLink(link)} onPatch={patch => actions.onPatchLink(link, patch)} onSaveShared={groupID => actions.onSaveShared(link, groupID)} onToggleFavorite={() => actions.onToggleFavorite(link)} />)
  const children = group.children || []
  return <section ref={node => { setDropRef(node); sortable.setNodeRef(node) }} id={`group-${group.id}`} data-group-id={group.id} className={`group-section ${group.parent_id ? 'subgroup' : ''}`} style={sectionStyle}>
    <div className="group-title"><div>{group.parent_id ? <h3>{groupIcon}{group.name}</h3> : <h2>{groupIcon}{group.name}</h2>}<p>{filtering ? ownLinks.length : (group.link_count ?? ownLinks.length)} 张卡片{shared && ` · ${group.owner_name || '其他成员'}共享`}{filtering && !shared && ' · 清除筛选后可拖拽排序'}{!filtering && group.sort_mode !== 'manual' && ' · 切换为手动排序后可拖拽'}</p></div><div className="group-controls">{!shared && <><button type="button" className="icon-button" aria-label={`拖动分组 ${group.name}`} disabled={group.name === '未分组'} {...sortable.attributes} {...sortable.listeners}><GripVertical size={16} /></button><button type="button" className="icon-button" title="新建卡片" aria-label={`在 ${group.name} 新建卡片`} onClick={() => actions.onNewLink(group.id)}><Link2 size={17} /></button></>}{!group.parent_id && <button type="button" className="icon-button" title="批量选择" aria-label={`批量选择 ${group.name} 中的卡片`} onClick={onSelectMode}><CheckSquare size={17} /></button>}<button type="button" className="icon-button" title={ownLinks.length ? '测试分组内全部连接' : '分组内没有可测试的卡片'} aria-label={`测试 ${group.name} 中的全部连接`} disabled={!ownLinks.length || probingGroup} onClick={() => actions.onProbeLinks(ownLinks.map(link => link.id))}>{probingGroup ? <LoaderCircle className="spin" size={17} /> : <Activity size={17} />}</button><button type="button" className="icon-button" aria-label={collapsed ? '展开' : '折叠'} aria-expanded={!collapsed} onClick={() => onToggle(group.id)}>{collapsed ? <ChevronRight size={18} /> : <ChevronDown size={18} />}</button><Dropdown><DropdownTrigger asChild><button type="button" className="icon-button" aria-label={`分组设置 ${group.name}`}><MoreHorizontal size={18} /></button></DropdownTrigger><DropdownContent align="end">{shared ? <DropdownItem icon={<EyeOff size={14} />} onSelect={() => actions.onHideShared(group)}>隐藏共享分组</DropdownItem> : <>
      <DropdownItem icon={<Pencil size={14} />} onSelect={() => actions.onEditGroup(group)}>重命名 / 移动</DropdownItem>
      {!group.parent_id && group.name !== '未分组' && <><DropdownItem icon={<FolderPlus size={14} />} onSelect={() => actions.onAddChild(group)}>新建子分组</DropdownItem><DropdownItem icon={<UserPlus size={14} />} onSelect={() => actions.onMembers(group)}>成员管理</DropdownItem></>}
      {view !== 'list' && !group.parent_id && <DropdownSub><DropdownSubTrigger icon={<Columns3 size={14} />}>列数</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value={String(group.columns)} onValueChange={value => actions.onPatchGroup(group, { columns: Number(value) })}><DropdownRadioItem value="0">自动列数</DropdownRadioItem>{[2, 3, 4, 5, 6].map(value => <DropdownRadioItem key={value} value={String(value)}>{value} 列</DropdownRadioItem>)}</DropdownRadioGroup></DropdownSubContent></DropdownSub>}
      <DropdownSub><DropdownSubTrigger icon={<ArrowDownUp size={14} />}>排序方式</DropdownSubTrigger><DropdownSubContent><DropdownRadioGroup value={group.sort_mode} onValueChange={value => actions.onPatchGroup(group, { sort_mode: value })}><DropdownRadioItem value="manual">手动排序</DropdownRadioItem><DropdownRadioItem value="name">按名称</DropdownRadioItem><DropdownRadioItem value="clicks">按打开次数</DropdownRadioItem><DropdownRadioItem value="recent">按添加时间</DropdownRadioItem></DropdownRadioGroup></DropdownSubContent></DropdownSub>
      {group.name !== '未分组' && <><DropdownSeparator /><DropdownItem className="danger" icon={<Trash2 size={14} />} onSelect={() => actions.onDeleteGroup(group)}>删除分组</DropdownItem></>}
    </>}</DropdownContent></Dropdown></div></div>
    {!collapsed && <><SortableContext items={ownLinks.map(link => `link-${link.id}`)} strategy={rectSortingStrategy}><div className={`link-grid ${view} ${view !== 'list' && group.columns >= 2 ? 'fixed-columns' : ''}`} data-columns={group.columns || undefined} style={gridStyle}>{renderCards}</div></SortableContext>{ownLinks.length === 0 && <EmptyState icon={<FolderOpen size={28} />} title="这个分组还是空的" description={shared ? '所有者尚未共享可见卡片。' : '点击上方的加号，添加第一张卡片。'} />}</>}
    {!collapsed && children.length > 0 && <div className="group-children">{shared ? children.map(child => <GroupSection key={child.id} {...{ group: child, links, groups, view, isCollapsed, filtering, selected, selectionMode, probing, shared, query, onToggle, onSelect, onSelectMode, actions }} />) : <SortableContext items={children.map(child => `group-sort-${child.id}`)}>{children.map(child => <GroupSection key={child.id} {...{ group: child, links, groups, view, isCollapsed, filtering, selected, selectionMode, probing, shared, query, onToggle, onSelect, onSelectMode, actions }} />)}</SortableContext>}</div>}
  </section>
}
