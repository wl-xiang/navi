import { useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'
import type { Group, Link, Visibility } from '../../types'
import type { LinkForm } from '../links/LinkDialog'
import { useUI } from '../theme/UIProvider'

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
    toast('已收藏一份到我的导航，默认为私有')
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

  return { saveLink, patchLink, deleteLink, saveShared, batchUpdate, batchDelete }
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
