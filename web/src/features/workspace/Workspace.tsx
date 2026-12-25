import { Fragment, useEffect, useMemo, useRef, useState } from 'react'
import { DndContext, DragOverlay, KeyboardSensor, PointerSensor, TouchSensor, closestCenter, useDroppable, useSensor, useSensors } from '@dnd-kit/core'
import { SortableContext, sortableKeyboardCoordinates, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { useQueryClient } from '@tanstack/react-query'
import { Activity, ArchiveRestore, Bell, CheckSquare, ChevronDown, ChevronRight, Compass, ExternalLink, Flame, Folder, FolderTree, Globe2, Import, Inbox, Layers, LayoutGrid, LayoutList, List, LockKeyhole, LogOut, Menu, PanelLeftClose, PanelLeftOpen, Plus, Search, Settings, Share2, ShieldAlert, SquarePlus, SquareStack, Star, Trash2, UserPlus, Users, X } from 'lucide-react'
import { api } from '../../lib/api'
import { matchesLink } from '../../lib/links'
import { currentPath, navigate, subscribePath } from '../../lib/router'
import type { Group, Link, User, Visibility } from '../../types'
import { Badge, Button, ConfirmDialog, EmptyState, Input, Modal, Spinner } from '../../components/ui'
import { Dropdown, DropdownContent, DropdownItem, DropdownSeparator, DropdownTrigger, Select } from '../../components/dropdown'
import { LinkCard } from '../links/LinkCard'
import { LinkDialog, type LinkForm } from '../links/LinkDialog'
import { GroupSection } from '../groups/GroupSection'
import { BatchAddDialog, GroupDialog, MemberDialog } from '../groups/GroupDialog'
import { SettingsDialog } from '../settings/SettingsDialog'
import { useUI } from '../theme/UIProvider'
import { ThemeToggle } from '../theme/ThemeToggle'
import { useWorkspaceData } from './useWorkspaceData'
import { usePreferences } from './usePreferences'
import { useGroupActions, useLinkActions } from './useWorkspaceActions'
import { useDnD } from './useDnD'

function RootGroupDrop() {
  const { setNodeRef, isOver } = useDroppable({ id: 'group-root', data: { type: 'group-root' } })
  return <div ref={setNodeRef} className={`root-group-drop ${isOver ? 'over' : ''}`}><FolderTree size={15} />将子分组拖到这里，移回顶层</div>
}

export function Workspace({ user, onPublic, onLogout }: { user: User; onPublic: () => void; onLogout: () => void }) {
  const queryClient = useQueryClient()
  const { toast, setAccent, setRadius } = useUI()
  const { groupsQuery, linksQuery, settingsQuery, groups, shared, links, flatGroups } = useWorkspaceData()
  const updateUser = (next: User) => queryClient.setQueryData(['me'], next)
  const { prefs, save: savePreferences } = usePreferences(user, updateUser)
  const invalidateData = () => {
    void queryClient.invalidateQueries({ queryKey: ['groups'] })
    void queryClient.invalidateQueries({ queryKey: ['links'] })
    void queryClient.invalidateQueries({ queryKey: ['public'] })
  }
  const { saveLink, patchLink, deleteLink, saveShared, saveSharedBatch, toggleFavorite, batchUpdate, batchDelete, probeLinks } = useLinkActions({ links, invalidate: invalidateData })
  const { saveGroup, removeGroup, patchGroup } = useGroupActions({ invalidate: invalidateData })
  const { activeLink, setActiveLink, dragEnd } = useDnD({ groups, shared, links, flatGroups, invalidate: invalidateData })

  const [search, setSearch] = useState(''), [filter, setFilter] = useState('all'), [activeGroup, setActiveGroup] = useState(0)
  const [linkDialog, setLinkDialog] = useState(false), [editingLink, setEditingLink] = useState<Link | null>(null), [initialURL, setInitialURL] = useState(''), [initialTitle, setInitialTitle] = useState(''), [initialGroup, setInitialGroup] = useState(0)
  const [groupDialog, setGroupDialog] = useState(false), [editingGroup, setEditingGroup] = useState<Group | null>(null), [fixedParent, setFixedParent] = useState<number | undefined>(), [memberGroup, setMemberGroup] = useState<Group | null>(null), [deleteGroup, setDeleteGroup] = useState<Group | null>(null)
  const [batchDialog, setBatchDialog] = useState(false), [settingsOpen, setSettingsOpen] = useState(false), [settingsTab, setSettingsTab] = useState('account')
  const [selected, setSelected] = useState<Set<number>>(new Set()), [selectionMode, setSelectionMode] = useState(false), [dropActive, setDropActive] = useState(false)
  // probing 记录正在测试连接的卡片，用于按钮加载态与重复点击拦截。
  const [probing, setProbing] = useState<Set<number>>(new Set())
  // deleteTarget 承载待确认的删除操作：开启「删除确认弹窗」时先弹窗，关闭时直接执行。
  const [deleteTarget, setDeleteTarget] = useState<{ kind: 'link'; link: Link } | { kind: 'links'; ids: number[] } | null>(null)
  // 常用智能区默认折叠，折叠状态记在本地，老用户也能看到更多分组内容。
  const [collapsedSmart, setCollapsedSmart] = useState<Set<string>>(() => {
    try {
      const saved = JSON.parse(localStorage.getItem('navi-smart-collapsed') || 'null') as unknown
      if (Array.isArray(saved)) return new Set(saved.filter((item): item is string => typeof item === 'string'))
    } catch { /* 忽略损坏的本地缓存 */ }
    return new Set(['frequent'])
  })
  const toggleSmart = (id: string) => setCollapsedSmart(current => {
    const next = new Set(current)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    try { localStorage.setItem('navi-smart-collapsed', JSON.stringify([...next])) } catch { /* 忽略隐私模式写入失败 */ }
    return next
  })
  // 分组侧栏收起状态同样记在本地，刷新后保持上次的选择。
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => { try { return localStorage.getItem('navi-sidebar-collapsed') === '1' } catch { return false } })
  const toggleSidebar = () => setSidebarCollapsed(current => {
    const next = !current
    try { localStorage.setItem('navi-sidebar-collapsed', next ? '1' : '0') } catch { /* 忽略隐私模式写入失败 */ }
    return next
  })
  const [path, setPath] = useState(currentPath())
  const searchRef = useRef<HTMLInputElement>(null)
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }), useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }), useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }))

  const filtering = !!search.trim() || filter !== 'all'
  // 搜索同时覆盖备用网址与所属分组名，避免记得分组名却记不清卡片标题时搜不到。
  const groupNameByID = useMemo(() => new Map(flatGroups.map(group => [group.id, group.name])), [flatGroups])
  const ownVisible = useMemo(() => links.filter(link => matchesLink(link, search, filter, groupNameByID.get(link.group_id) || '')), [links, search, filter, groupNameByID])
  const sharedVisible = useMemo(() => shared.map(item => ({ ...item, links: item.links.filter(link => matchesLink({ ...link, shared: true }, search, filter)) })).filter(item => !prefs.hidden_shared_groups.includes(item.group.id)), [shared, search, filter, prefs.hidden_shared_groups])
  const frequent = useMemo(() => (prefs.show_frequent && !filtering ? [...links].filter(link => link.click_count > 0).sort((a, b) => b.click_count - a.click_count).slice(0, 8) : []), [links, filtering, prefs.show_frequent])
  // 选中项可能同时包含自己的卡片和共享卡片：自己的卡片可移动/删除，共享卡片只能批量添加到自己的分组。
  const selectedOwnIDs = useMemo(() => links.filter(link => selected.has(link.id)).map(link => link.id), [links, selected])
  const selectedShared = useMemo(() => shared.flatMap(item => item.links).filter(link => selected.has(link.id)), [shared, selected])
  const selectedAllIDs = useMemo(() => [...new Set([...selectedOwnIDs, ...selectedShared.map(link => link.id)])], [selectedOwnIDs, selectedShared])

  useEffect(() => subscribePath(setPath), [])
  useEffect(() => { setAccent(prefs.accent || 'blue'); setRadius(prefs.radius || 20) }, [prefs.accent, prefs.radius, setAccent, setRadius])
  useEffect(() => {
    if (path !== '/add') return
    const params = new URLSearchParams(location.search)
    setEditingLink(null)
    setInitialGroup(0)
    setInitialURL(params.get('url') || '')
    setInitialTitle(params.get('title') || '')
    setLinkDialog(true)
  }, [path])
  // 图标抓取在后台恢复并去重，前端只要还有 pending 就持续轮询，不再 3 次后放弃让卡片永远停在「抓取中」。
  const hasPending = links.some(link => link.fetch_state === 'pending')
  useEffect(() => {
    if (!hasPending) return
    const timer = window.setInterval(() => { void linksQuery.refetch() }, 1500)
    return () => window.clearInterval(timer)
  }, [hasPending, linksQuery])
  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if (event.key === 'Escape') { setSelected(new Set()); setSelectionMode(false); return }
      if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey) return
      const target = event.target as HTMLElement | null
      if (target && (target.closest('input, textarea, select, [contenteditable="true"]') || target.isContentEditable)) return
      event.preventDefault()
      searchRef.current?.focus()
      searchRef.current?.select()
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  useEffect(() => {
    let dragged = 0
    const over = (event: DragEvent) => { if (event.dataTransfer?.types.includes('text/uri-list')) { event.preventDefault(); dragged++; setDropActive(true) } }
    const leave = (_event: DragEvent) => { dragged--; if (dragged <= 0) { dragged = 0; setDropActive(false) } }
    const drop = (event: DragEvent) => {
      event.preventDefault()
      dragged = 0
      setDropActive(false)
      const url = event.dataTransfer?.getData('text/uri-list') || event.dataTransfer?.getData('text/plain')
      if (url) {
        setEditingLink(null)
        setInitialGroup(0)
        setInitialURL(url)
        setInitialTitle('')
        setLinkDialog(true)
      }
    }
    window.addEventListener('dragenter', over)
    window.addEventListener('dragover', over)
    window.addEventListener('dragleave', leave)
    window.addEventListener('drop', drop)
    return () => {
      window.removeEventListener('dragenter', over)
      window.removeEventListener('dragover', over)
      window.removeEventListener('dragleave', leave)
      window.removeEventListener('drop', drop)
    }
  }, [])
  useEffect(() => {
    const sections = groups.map(group => document.getElementById(`group-${group.id}`)).filter((element): element is HTMLElement => !!element)
    if (!sections.length) return
    const observer = new IntersectionObserver(entries => {
      const visible = entries.filter(entry => entry.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
      if (visible[0]) setActiveGroup(Number((visible[0].target as HTMLElement).dataset.groupId))
    }, { rootMargin: '-12% 0px -68% 0px', threshold: [0, 0.1] })
    sections.forEach(section => observer.observe(section))
    return () => observer.disconnect()
  }, [groups, filtering])

  // 侧栏渲染与否决定 layout 列模板：无侧栏（收起或分组数不足）时必须同样标记 sidebar-collapsed，
  // 否则唯一的 .workspace-content 会被自动放置进 216px 的侧栏列，宽屏下内容区被压到极窄。
  const showSidebar = !sidebarCollapsed && groups.length > 1
  const openSettings = (tab = 'account') => { setSettingsTab(tab); setSettingsOpen(true) }
  const jumpToGroup = (id: number) => { setActiveGroup(id); document.getElementById(`group-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }
  // 折叠状态：筛选期间自动展开，避免命中的卡片被折叠分组藏起来。
  const isCollapsed = (id: number) => !filtering && prefs.collapsed_groups.includes(id)
  const toggleGroup = (id: number) => {
    const collapsed = prefs.collapsed_groups.includes(id)
    void savePreferences({ ...prefs, collapsed_groups: collapsed ? prefs.collapsed_groups.filter(value => value !== id) : [...prefs.collapsed_groups, id] }).catch(() => undefined)
  }
  const selectLink = (id: number) => {
    setSelectionMode(true)
    setSelected(current => {
      const next = new Set(current)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }
  const openNewLink = (groupID = flatGroups[0]?.id || 0) => {
    setEditingLink(null)
    setInitialGroup(groupID)
    setInitialURL('')
    setInitialTitle('')
    setLinkDialog(true)
  }
  const handleSaveLink = async (form: LinkForm, iconFile: File | null) => {
    await saveLink(form, iconFile, editingLink)
    if (currentPath() === '/add') {
      // 从书签栏小窗打开 /add 时保存后直接关闭窗口；浏览器不允许关闭的标签页则回到工作区。
      window.close()
      window.setTimeout(() => { if (!window.closed) navigate('/', true) }, 150)
    }
  }
  const hideShared = async (group: Group) => { await savePreferences({ ...prefs, hidden_shared_groups: [...new Set([...prefs.hidden_shared_groups, group.id])] }).catch(() => undefined) }
  const clearSelection = () => { setSelected(new Set()); setSelectionMode(false) }
  const handleBatchUpdate = async (patch: { group_id?: number; visibility?: Visibility }) => {
    await batchUpdate(new Set(selectedOwnIDs), patch)
    clearSelection()
  }
  const handleBatchDelete = async () => {
    await batchDelete(new Set(selectedOwnIDs))
    clearSelection()
  }
  const handleBatchSaveShared = async (groupID: number) => {
    try {
      const saved = await saveSharedBatch(selectedShared.map(link => link.id), groupID)
      clearSelection()
      const name = flatGroups.find(group => group.id === groupID)?.name || '我的分组'
      toast(`已将 ${saved} 张卡片添加到「${name}」，默认为私有`)
    } catch (error) {
      toast(error instanceof Error ? error.message : '添加到我的分组失败', 'error')
    }
  }
  // requestDeleteLink / requestBatchDelete：按设置决定是否先弹出删除确认弹窗。
  const requestDeleteLink = (link: Link) => {
    if (prefs.confirm_delete) setDeleteTarget({ kind: 'link', link })
    else void deleteLink(link)
  }
  const requestBatchDelete = () => {
    if (!selectedOwnIDs.length) return
    if (prefs.confirm_delete) setDeleteTarget({ kind: 'links', ids: selectedOwnIDs })
    else void handleBatchDelete()
  }
  const confirmDelete = async () => {
    const target = deleteTarget
    if (!target) return
    setDeleteTarget(null)
    if (target.kind === 'link') await deleteLink(target.link)
    else { await batchDelete(new Set(target.ids)); clearSelection() }
  }

  // handleProbe 统一处理单张、整组与多选探测，结束后汇总正常/失败数量。
  const handleProbe = async (ids: number[]) => {
    const unique = [...new Set(ids)]
    if (!unique.length) return
    setProbing(current => new Set([...current, ...unique]))
    try {
      const links = await probeLinks(unique)
      const ok = links.filter(item => item.check_state === 'ok').length
      const failed = links.length - ok
      toast(failed ? `测试完成：${ok} 张连接正常，${failed} 张失败` : `测试完成：${links.length} 张连接正常`)
    } catch (error) {
      toast(error instanceof Error ? error.message : '测试连接失败', 'error')
    } finally {
      setProbing(current => { const next = new Set(current); unique.forEach(id => next.delete(id)); return next })
    }
  }

  const groupActions = {
    onEditGroup: (group: Group) => { setEditingGroup(group); setFixedParent(undefined); setGroupDialog(true) },
    onDeleteGroup: setDeleteGroup,
    onAddChild: (group: Group) => { setEditingGroup(null); setFixedParent(group.id); setGroupDialog(true) },
    onMembers: (group: Group) => setMemberGroup(group),
    onPatchGroup: (group: Group, patch: { columns?: number; sort_mode?: string }) => void patchGroup(group, patch),
    onNewLink: openNewLink,
    onEditLink: (link: Link) => { setEditingLink(link); setInitialGroup(0); setLinkDialog(true) },
    onDeleteLink: requestDeleteLink,
    onPatchLink: (link: Link, patch: { group_id?: number; visibility?: Visibility }) => void patchLink(link, patch),
    onSaveShared: (link: Link, groupID: number) => void saveShared(link, groupID).catch(error => toast(error instanceof Error ? error.message : '添加失败', 'error')),
    onToggleFavorite: (link: Link) => void toggleFavorite(link),
    onHideShared: (group: Group) => void hideShared(group),
    onProbeLinks: (ids: number[]) => void handleProbe(ids),
  }

  const renderSmart = (id: string, title: string, items: Link[], Icon: typeof Flame) => {
    const collapsed = collapsedSmart.has(id)
    const toggle = () => toggleSmart(id)
    return <section className="smart-section"><button type="button" className="smart-heading" aria-expanded={!collapsed} onClick={toggle}><Icon size={19} /><h2>{title}</h2><span className="smart-count">{items.length} 张卡片</span>{collapsed ? <ChevronRight size={17} /> : <ChevronDown size={17} />}</button>{!collapsed && <div className={`link-grid ${prefs.card_view}`}>{items.map(link => <LinkCard key={link.id} link={link} view={prefs.card_view} groups={flatGroups} query={search} selected={selected.has(link.id)} selectionMode={selectionMode} testing={probing.has(link.id)} onTest={() => void handleProbe([link.id])} onSelect={() => selectLink(link.id)} onEdit={() => { setEditingLink(link); setLinkDialog(true) }} onDelete={() => requestDeleteLink(link)} onPatch={patch => void patchLink(link, patch)} onToggleFavorite={() => void toggleFavorite(link)} />)}</div>}</section>
  }

  if (groupsQuery.isLoading || linksQuery.isLoading) return <Spinner label="正在整理你的导航" />
  if (groupsQuery.error || linksQuery.error) return <EmptyState title="导航数据加载失败" description={(groupsQuery.error || linksQuery.error)?.message || '请检查服务状态后重试'} action={<Button onClick={() => { void groupsQuery.refetch(); void linksQuery.refetch() }}>重新加载</Button>} />
  const visibleGroups = groups.filter(group => !filtering || ownVisible.some(link => link.group_id === group.id || group.children?.some(child => child.id === link.group_id)))

  return <div className="workspace" onClick={event => { if (event.target === event.currentTarget && selectionMode) { setSelected(new Set()); setSelectionMode(false) } }}>
    <div className="page-background" style={prefs.background ? { backgroundImage: `url(/files/${prefs.background})` } : undefined} /><div className="ambient" />
    <header className="app-header glass">
      <button className="header-brand" onClick={onPublic} aria-label="查看公开页">{settingsQuery.data?.site_logo ? <img src={`/files/${settingsQuery.data.site_logo}`} alt="" /> : <span className="brand-mark">N</span>}<strong>{settingsQuery.data?.site_title || 'Navi'}</strong></button>
      <div className="header-search"><div className="search-box"><Search size={18} /><Input ref={searchRef} value={search} onChange={e => setSearch(e.target.value)} placeholder="搜索标题、网址、备注、域名或分组（按 / 聚焦）" aria-label="搜索我的卡片" aria-keyshortcuts="/" /></div></div>
      <div className="header-actions">
        <div className="segmented" aria-label="卡片显示方式">{([['detail', LayoutGrid, '详情'], ['compact', LayoutList, '简洁'], ['list', List, '列表']] as const).map(([view, Icon, label]) => <button type="button" key={view} aria-label={label} aria-pressed={prefs.card_view === view} className={prefs.card_view === view ? 'active' : ''} title={label} onClick={() => void savePreferences({ ...prefs, card_view: view }).catch(() => undefined)}><Icon size={17} /><span className="view-label">{label}</span></button>)}</div>
        <ThemeToggle />
        <Button variant="ghost" size="icon" onClick={onPublic} title="公开页" aria-label="公开页"><Globe2 size={19} /></Button>
        <Button variant="ghost" size="icon" onClick={() => openSettings()} title="设置" aria-label="设置"><Settings size={19} /></Button>
        <div className="header-account-wrap"><Dropdown><DropdownTrigger asChild><Button className="header-account" variant="secondary"><Menu size={16} /> {user.display_name || user.username}</Button></DropdownTrigger><DropdownContent align="end"><DropdownItem icon={<Settings size={14} />} onSelect={() => openSettings()}>个人设置</DropdownItem>{user.role === 'admin' && <><DropdownItem icon={<UserPlus size={14} />} onSelect={() => openSettings('users')}>用户管理</DropdownItem><DropdownItem icon={<Globe2 size={14} />} onSelect={() => openSettings('site')}>网站设置</DropdownItem><DropdownItem icon={<ArchiveRestore size={14} />} onSelect={() => openSettings('backup')}>备份恢复</DropdownItem></>}<DropdownSeparator /><DropdownItem icon={<ExternalLink size={14} />} onSelect={() => onPublic()}>公开页</DropdownItem><DropdownItem icon={<LogOut size={14} />} onSelect={async () => { try { await api.post('/api/auth/logout') } catch { /* 会话可能已过期，仍要清理本地状态 */ } onLogout() }}>退出登录</DropdownItem></DropdownContent></Dropdown></div>
      </div>
    </header>
    <main className="workspace-main"><div className={`workspace-layout ${showSidebar ? '' : 'sidebar-collapsed'}`}>
      {showSidebar && <aside className="group-sidebar" aria-label="分组侧栏"><div className="group-sidebar-head"><div className="group-sidebar-title">分组</div><button type="button" className="sidebar-toggle" aria-label="收起分组侧栏" aria-expanded="true" title="收起分组侧栏" onClick={toggleSidebar}><PanelLeftClose size={17} /></button></div>{groups.map(group => <Fragment key={group.id}><button type="button" className={`sidebar-item ${activeGroup === group.id ? 'active' : ''}`} aria-current={activeGroup === group.id ? 'true' : undefined} onClick={() => jumpToGroup(group.id)}>{group.name === '未分组' ? <Inbox size={15} /> : <FolderTree size={15} />}<span className="sidebar-label">{group.name}</span><span className="sidebar-count">{filtering ? ownVisible.filter(link => link.group_id === group.id).length : group.link_count}</span></button>{group.children?.map(child => <button type="button" key={child.id} className={`sidebar-item sub ${activeGroup === child.id ? 'active' : ''}`} aria-current={activeGroup === child.id ? 'true' : undefined} onClick={() => jumpToGroup(child.id)}><span className="sidebar-label">{child.name}</span><span className="sidebar-count">{filtering ? ownVisible.filter(link => link.group_id === child.id).length : child.link_count}</span></button>)}</Fragment>)}</aside>}
      <div className="workspace-content">
      <div className="workspace-intro"><div><div className="workspace-title-row">{sidebarCollapsed && groups.length > 1 && <button type="button" className="sidebar-expand" aria-label="展开分组侧栏" aria-expanded="false" title="展开分组侧栏" onClick={toggleSidebar}><PanelLeftOpen size={18} /></button>}<h1><Compass size={27} />我的导航</h1></div><p>{links.length} 张卡片 · {groups.length} 个顶层分组 · 所有资源均可离线使用</p></div><div className="workspace-actions"><Button variant="secondary" onClick={() => { setEditingGroup(null); setFixedParent(undefined); setGroupDialog(true) }}><Plus size={16} /> 新建分组</Button><Button variant="secondary" onClick={() => setBatchDialog(true)}><SquareStack size={16} /> 批量添加</Button><Button variant="secondary" onClick={() => openSettings('data')}><Import size={16} /> 导入 / 导出</Button><Button onClick={() => openNewLink()}><SquarePlus size={18} /> 添加网址</Button></div></div>
      {user.password_is_default && !prefs.dismiss_default_password && <div className="default-banner"><Bell size={18} /><span>当前仍在使用初始密码，建议立即修改。</span><Button size="sm" variant="ghost" onClick={() => openSettings('account')}>去修改</Button><button className="icon-button" aria-label="关闭默认密码提示" onClick={() => void savePreferences({ ...prefs, dismiss_default_password: true })}><X size={16} /></button></div>}
      <div className="filter-row"><div className="filter-pills">{([['all', '全部', Layers], ['public', '公开', Globe2], ['private', '私有', LockKeyhole], ['favorite', '收藏', Star], ['grouped', '分组可见', Folder], ['shared', '与我共享', Share2], ['invalid', '失效', ShieldAlert]] as const).map(([value, label, Icon]) => <button key={value} className={filter === value ? 'active' : ''} onClick={() => setFilter(value)}><Icon size={14} />{label}</button>)}</div><span className="filter-count">{ownVisible.length + sharedVisible.reduce((sum, item) => sum + item.links.length, 0)} 个结果</span></div>
      {groups.length > 1 && <nav className="group-nav" aria-label="分组导航">{groups.map(group => <button key={group.id} className={activeGroup === group.id ? 'active' : ''} onClick={() => jumpToGroup(group.id)}>{group.name === '未分组' ? <Inbox size={14} /> : <FolderTree size={14} />}{group.name} <Badge>{group.link_count}</Badge></button>)}</nav>}
      {selectionMode && <div className="selection-toolbar"><strong><CheckSquare size={16} />已选 {selected.size} 张卡片</strong><Button variant="secondary" size="sm" onClick={() => void handleProbe(selectedAllIDs)} loading={selectedAllIDs.some(id => probing.has(id))} disabled={!selectedAllIDs.length}><Activity size={15} /> 测试连接</Button>{selectedShared.length > 0 && <Select style={{ width: 170 }} value="" onValueChange={value => { if (value) void handleBatchSaveShared(Number(value)) }} placeholder="添加到我的分组" aria-label="把选中的共享卡片添加到我的分组" options={flatGroups.map(group => ({ value: String(group.id), label: group.name }))} />}{selectedOwnIDs.length > 0 && <><Select style={{ width: 150 }} value="" onValueChange={value => { if (value) void handleBatchUpdate({ group_id: Number(value) }) }} placeholder="移动到分组" options={flatGroups.map(group => ({ value: String(group.id), label: group.name }))} /><Select style={{ width: 140 }} value="" onValueChange={value => { if (value) void handleBatchUpdate({ visibility: value as Visibility }) }} placeholder="修改可见范围" options={[{ value: 'private', label: '私有' }, { value: 'grouped', label: '分组可见' }, { value: 'public', label: '公开' }]} /><Button variant="danger" size="sm" onClick={requestBatchDelete}><Trash2 size={15} /> 删除</Button></>}<Button variant="ghost" size="sm" onClick={clearSelection}>取消</Button></div>}
      {frequent.length > 0 && renderSmart('frequent', '常用', frequent, Flame)}
      {filtering && ownVisible.length === 0 && sharedVisible.every(item => item.links.length === 0) ? <EmptyState title="没有符合条件的卡片" description="可以清除关键词和筛选条件后重新查看。" action={<Button variant="secondary" onClick={() => { setSearch(''); setFilter('all') }}>清除筛选</Button>} /> : <DndContext sensors={sensors} collisionDetection={closestCenter} onDragStart={event => { const link = event.active.data.current?.link; setActiveLink(link || null) }} onDragCancel={() => setActiveLink(null)} onDragEnd={event => void dragEnd(event)}><SortableContext items={groups.filter(group => group.name !== '未分组').map(group => `group-sort-${group.id}`)} strategy={verticalListSortingStrategy}>{flatGroups.some(group => group.parent_id !== 0) && <RootGroupDrop />}<div className="group-board">{visibleGroups.map(group => <GroupSection key={group.id} group={group} links={ownVisible} groups={flatGroups} query={search} view={prefs.card_view} isCollapsed={isCollapsed} filtering={filtering} selected={selected} selectionMode={selectionMode} probing={probing} onToggle={toggleGroup} onSelect={selectLink} onSelectMode={() => setSelectionMode(true)} actions={groupActions} />)}</div></SortableContext><DragOverlay dropAnimation={{ duration: 160, easing: 'cubic-bezier(.2,.8,.2,1)' }}>{activeLink && <LinkCard link={activeLink} view={prefs.card_view} groups={flatGroups} overlay onSelect={() => undefined} onEdit={() => undefined} onDelete={() => undefined} onPatch={() => undefined} onToggleFavorite={() => undefined} onTest={() => undefined} />}</DragOverlay></DndContext>}
      {sharedVisible.length > 0 && <section className="shared-section"><div className="shared-title"><h2><Users size={20} />与我共享的分组</h2><Badge><Users size={13} /> 只读 · 可添加到我的分组</Badge></div><div className="group-board">{sharedVisible.map(item => <GroupSection key={item.group.id} group={{ ...item.group, shared: true, owner_name: item.owner.display_name }} links={item.links} groups={flatGroups} query={search} view={prefs.card_view} isCollapsed={isCollapsed} filtering={filtering} selected={selected} selectionMode={selectionMode} probing={probing} shared onToggle={toggleGroup} onSelect={selectLink} onSelectMode={() => setSelectionMode(true)} actions={groupActions} />)}</div></section>}
      {prefs.hidden_shared_groups.length > 0 && <div className="setting-row"><span className="muted">已隐藏 {prefs.hidden_shared_groups.length} 个共享分组</span><Button variant="ghost" size="sm" onClick={() => void savePreferences({ ...prefs, hidden_shared_groups: [] })}>全部取消隐藏</Button></div>}
      {!filtering && links.length === 0 && <EmptyState icon={<SquarePlus size={30} />} title="从第一张卡片开始" description="添加常用网址，或把浏览器地址栏中的链接直接拖到页面。" action={<Button onClick={() => openNewLink()}><SquarePlus size={17} /> 添加网址</Button>} />}
      </div>
    </div></main>
    <LinkDialog open={linkDialog} onOpenChange={open => { setLinkDialog(open); if (!open && currentPath() === '/add') navigate('/', true) }} link={editingLink} groups={flatGroups} initialGroup={initialGroup} initialURL={initialURL} initialTitle={initialTitle} onSave={handleSaveLink} />
    <GroupDialog open={groupDialog} onOpenChange={setGroupDialog} group={editingGroup} groups={flatGroups} fixedParent={fixedParent} onSave={(name, parentID) => saveGroup(name, parentID, editingGroup, fixedParent)} />
    <BatchAddDialog open={batchDialog} onOpenChange={setBatchDialog} groups={flatGroups} onSave={async (groupID, urls) => { await api.post('/api/links/batch', { group_id: groupID, visibility: 'private', urls }); invalidateData(); toast(`已添加 ${urls.length} 张卡片，标题和图标将在后台获取`) }} />
    <MemberDialog open={!!memberGroup} onOpenChange={open => { if (!open) setMemberGroup(null) }} group={memberGroup} />
    <SettingsDialog open={settingsOpen} onOpenChange={setSettingsOpen} initialTab={settingsTab} user={user} onUser={updateUser} onPreferences={savePreferences} onDataChanged={invalidateData} onLogout={onLogout} />
    <Modal open={!!deleteGroup} onOpenChange={open => { if (!open) setDeleteGroup(null) }} title={`删除分组"${deleteGroup?.name || ''}"`} description="可以选择保留卡片，或将分组和卡片一并移入回收站。"><div className="form-actions"><Button variant="ghost" onClick={() => setDeleteGroup(null)}>取消</Button><Button variant="secondary" onClick={() => { if (deleteGroup) void removeGroup(deleteGroup, true); setDeleteGroup(null) }}>卡片移到未分组</Button><Button variant="danger" onClick={() => { if (deleteGroup) void removeGroup(deleteGroup, false); setDeleteGroup(null) }}>一并删除</Button></div></Modal>
    {dropActive && <div className="drop-overlay">松开以添加网址</div>}
    <ConfirmDialog open={!!deleteTarget} onOpenChange={open => { if (!open) setDeleteTarget(null) }} title={deleteTarget?.kind === 'link' ? `删除卡片"${deleteTarget.link.title}"` : `删除选中的 ${deleteTarget?.ids.length || 0} 张卡片`} description="卡片会移入回收站并保留 30 天，可在「设置 → 数据与回收站」恢复。" confirmLabel="删除" danger onConfirm={confirmDelete} />
  </div>
}
