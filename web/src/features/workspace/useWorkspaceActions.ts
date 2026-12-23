import { useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'
import type { Group, Link, Visibility } from '../../types'
import type { LinkForm } from '../links/LinkDialog'
import { useUI } from '../theme/UIProvider'
import type { GroupsResponse } from './useWorkspaceData'

// useLinkActions 收敛所有卡片写操作，失败时以服务端数据为准重新拉取。
export function useLinkActions(params: { links: Link[]; invalidate: () => void }) {
  const { links, invalidate } = params
  const queryClient = useQueryClient()
  const { toast } = useUI()

  const saveLink = async (form: LinkForm, iconFile: File | null, editingLink: Link | null) => {
    if (editingLink) {
      const updated = await api.patch<Link>(`/api/links/${editingLink.id}`, form)
      if (iconFile) await api.upload(`/api/links/${updated.id}/icon`, iconFile)
      toast('卡片已保存')
    } else {
      const result = await api.post<{ link: Link; duplicates: Link[] }>('/api/links', form)
      if (iconFile) await api.upload(`/api/links/${result.link.id}/icon`, iconFile)
      toast('卡片已添加')
      const duplicate = result.duplicates[0]
      if (duplicate) {
        toast(`该网址已存在于「${duplicate.group_name || '某分组'}」`, 'success', {
          label: '前往查看',
          run: () => {
            const element = document.querySelector(`[data-link-id="${duplicate.id}"]`)
            element?.scrollIntoView({ behavior: 'smooth', block: 'center' })
            element?.classList.add('highlight')
            setTimeout(() => element?.classList.remove('highlight'), 2000)
          },
        })
      }
    }
    invalidate()
  }

  const patchLink = async (link: Link, patch: { group_id?: number; visibility?: Visibility }) => {
    const previous = links
    queryClient.setQueryData(['links'], links.map(item => (item.id === link.id ? { ...item, ...patch } : item)))
    try {
      await api.patch(`/api/links/${link.id}`, patch)
      invalidate()
    } catch (error) {
      queryClient.setQueryData(['links'], previous)
      invalidate()
      toast(error instanceof Error ? error.message : '保存失败', 'error')
    }
  }

  const deleteLink = async (link: Link) => {
    const previous = links
    queryClient.setQueryData(['links'], links.filter(item => item.id !== link.id))
    try {
      await api.delete(`/api/links/${link.id}`)
      invalidate()
      toast('卡片已移入回收站', 'success', {
        label: '撤销',
        run: () => {
          void api.post('/api/trash/restore', { ids: [link.id], kind: 'link' }).then(invalidate)
        },
      })
    } catch (error) {
      queryClient.setQueryData(['links'], previous)
      toast(error instanceof Error ? error.message : '删除失败', 'error')
    }
  }

  const saveShared = async (link: Link, groupID: number) => {
    await api.post(`/api/links/${link.id}/save`, { group_id: groupID })
    invalidate()
    toast('已添加到我的导航，默认为私有')
  }

  // saveSharedBatch 把多选中的共享卡片一次复制到自己的分组或未分组。
  const saveSharedBatch = async (ids: number[], groupID: number) => {
    const result = await api.post<{ saved: number }>('/api/links/save-batch', { ids, group_id: groupID })
    invalidate()
    return result.saved
  }

  // toggleFavorite 同时覆盖自己的卡片和共享卡片：先乐观更新两处缓存，失败后再以服务端数据为准回滚。
  const toggleFavorite = async (link: Link) => {
    const favorite = !link.favorite
    const previousLinks = queryClient.getQueryData<Link[]>(['links'])
    const previousGroups = queryClient.getQueryData<GroupsResponse>(['groups'])
    const mark = (items: Link[]) => items.map(item => (item.id === link.id ? { ...item, favorite } : item))
    if (previousLinks) queryClient.setQueryData(['links'], mark(previousLinks))
    if (previousGroups) queryClient.setQueryData(['groups'], { ...previousGroups, shared: previousGroups.shared.map(item => ({ ...item, links: mark(item.links) })) })
    try {
      await api.put(`/api/links/${link.id}/favorite`, { favorite })
      invalidate()
    } catch (error) {
      if (previousLinks) queryClient.setQueryData(['links'], previousLinks)
      if (previousGroups) queryClient.setQueryData(['groups'], previousGroups)
      invalidate()
      toast(error instanceof Error ? error.message : '收藏状态保存失败', 'error')
    }
  }

  const batchUpdate = async (selected: Set<number>, patch: { group_id?: number; visibility?: Visibility }) => {
    const ids = [...selected]
    const previous = links
    queryClient.setQueryData(['links'], links.map(link => (selected.has(link.id) ? { ...link, ...patch } : link)))
    try {
      await api.post('/api/links/batch-update', { ids, ...patch })
      invalidate()
      toast('批量修改已完成')
    } catch (error) {
      queryClient.setQueryData(['links'], previous)
      invalidate()
      toast(error instanceof Error ? error.message : '批量修改失败', 'error')
    }
  }

  const batchDelete = async (selected: Set<number>) => {
    const ids = [...selected]
    if (!ids.length) return
    const previous = links
    queryClient.setQueryData(['links'], links.filter(link => !selected.has(link.id)))
    try {
      await api.post('/api/links/batch-delete', { ids })
      invalidate()
      toast(`已将 ${ids.length} 张卡片移入回收站`, 'success', {
        label: '撤销',
        run: () => { void api.post('/api/trash/restore', { ids, kind: 'link' }).then(invalidate) },
      })
    } catch (error) {
      queryClient.setQueryData(['links'], previous)
      invalidate()
      toast(error instanceof Error ? error.message : '批量删除失败', 'error')
    }
  }

  // probeLinks 同步测试选定卡片（自有或共享可见），并把状态与延迟写回两处缓存。
  const probeLinks = async (ids: number[]) => {
    const result = await api.post<{ links: Array<Pick<Link, 'id' | 'check_state' | 'checked_at' | 'latency_ms'>> }>('/api/links/probe', { ids })
    const byID = new Map(result.links.map(item => [item.id, item]))
    const patch = (items: Link[]) => items.map(item => {
      const hit = byID.get(item.id)
      return hit ? { ...item, check_state: hit.check_state, checked_at: hit.checked_at, latency_ms: hit.latency_ms } : item
    })
    const previousLinks = queryClient.getQueryData<Link[]>(['links'])
    const previousGroups = queryClient.getQueryData<GroupsResponse>(['groups'])
    if (previousLinks) queryClient.setQueryData(['links'], patch(previousLinks))
    if (previousGroups) queryClient.setQueryData(['groups'], { ...previousGroups, shared: previousGroups.shared.map(item => ({ ...item, links: patch(item.links) })) })
    invalidate()
    return result.links
  }

  return { saveLink, patchLink, deleteLink, saveShared, saveSharedBatch, toggleFavorite, batchUpdate, batchDelete, probeLinks }
}

// useGroupActions 收敛分组写操作。
export function useGroupActions(params: { invalidate: () => void }) {
  const { invalidate } = params
  const { toast } = useUI()

  const saveGroup = async (name: string, parentID: number, editingGroup: Group | null, fixedParent?: number) => {
    if (editingGroup) {
      await api.patch(`/api/groups/${editingGroup.id}`, { name, parent_id: parentID })
    } else {
      await api.post('/api/groups', { name, parent_id: fixedParent ?? parentID })
    }
    invalidate()
    toast(editingGroup ? '分组已保存' : '分组已创建')
  }

  const removeGroup = async (group: Group, move: boolean) => {
    try {
      await api.delete(`/api/groups/${group.id}?move_links=${move}`)
      invalidate()
      if (move) {
        toast('分组已删除，卡片移到未分组')
      } else {
        toast('分组及卡片已移入回收站', 'success', {
          label: '撤销',
          run: () => { void api.post('/api/trash/restore', { ids: [group.id], kind: 'group' }).then(invalidate) },
        })
      }
    } catch (error) {
      toast(error instanceof Error ? error.message : '删除失败', 'error')
    }
  }

  const patchGroup = async (group: Group, patch: { columns?: number; sort_mode?: string }) => {
    try {
      await api.patch(`/api/groups/${group.id}`, patch)
      invalidate()
    } catch (error) {
      toast(error instanceof Error ? error.message : '分组设置失败', 'error')
    }
  }

  return { saveGroup, removeGroup, patchGroup }
}
