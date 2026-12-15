import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import type { DragEndEvent } from '@dnd-kit/core'
import { api } from '../../lib/api'
import { sortLinks } from '../../lib/links'
import type { Group, Link, SharedGroup } from '../../types'
import { useUI } from '../theme/UIProvider'

// useDnD 统一处理分组与卡片的拖拽；写操作失败时以服务端数据为准重新拉取。
export function useDnD(params: { groups: Group[]; shared: SharedGroup[]; links: Link[]; flatGroups: Group[]; invalidate: () => void }) {
  const { groups, shared, links, flatGroups, invalidate } = params
  const queryClient = useQueryClient()
  const { toast } = useUI()
  const [activeLink, setActiveLink] = useState<Link | null>(null)

  const fail = (error: unknown, message: string) => {
    invalidate()
    toast(error instanceof Error ? error.message : message, 'error')
  }

  const dragEnd = async (event: DragEndEvent) => {
    setActiveLink(null)
    const active = event.active.data.current
    const over = event.over?.data.current
    if (!active || !over || event.active.id === event.over?.id) return

    if (active.type === 'group' && over.type === 'group-root') {
      const source = active.group as Group
      if (!source.parent_id) return
      try {
        await api.patch(`/api/groups/${source.id}`, { parent_id: 0 })
        invalidate()
        toast('子分组已移回顶层')
      } catch (error) {
        fail(error, '分组移动失败')
      }
      return
    }

    if (active.type === 'group' && over.type === 'group') {
      const source = active.group as Group
      const target = over.group as Group
      if (source.parent_id !== 0) {
        const parentID = target.parent_id || target.id
        if (parentID === source.parent_id) {
          // 同一父级内拖拽：提交该层级的完整顺序。
          const parent = groups.find(group => group.id === source.parent_id)
          const siblings = parent?.children || []
          const from = siblings.findIndex(group => group.id === source.id)
          const to = siblings.findIndex(group => group.id === target.id)
          if (from < 0 || to < 0) return
          const ordered = [...siblings]
          ordered.splice(to, 0, ...ordered.splice(from, 1))
          try {
            await api.put('/api/groups/order', { parent_id: parentID, ids: ordered.map(group => group.id) })
            invalidate()
          } catch (error) {
            fail(error, '分组排序失败')
          }
          return
        }
        try {
          await api.patch(`/api/groups/${source.id}`, { parent_id: parentID })
          invalidate()
          const name = flatGroups.find(group => group.id === parentID)?.name || target.name
          toast(`已移动到「${name}」`)
        } catch (error) {
          fail(error, '分组移动失败')
        }
        return
      }
      if (target.parent_id !== 0) return
      const ordered = groups.filter(group => group.name !== '未分组')
      const from = ordered.findIndex(group => group.id === source.id)
      const to = ordered.findIndex(group => group.id === target.id)
      if (from < 0 || to < 0) return
      const previous = queryClient.getQueryData(['groups'])
      const moved = [...ordered]
      moved.splice(to, 0, ...moved.splice(from, 1))
      const ungrouped = groups.filter(group => group.name === '未分组')
      queryClient.setQueryData(['groups'], { owned: [...moved, ...ungrouped], shared })
      try {
        await api.put('/api/groups/order', { parent_id: 0, ids: moved.map(group => group.id) })
        invalidate()
      } catch (error) {
        queryClient.setQueryData(['groups'], previous)
        fail(error, '分组排序失败')
      }
      return
    }

    if (active.type !== 'link') return
    const moving = active.link as Link
    let targetGroupID = moving.group_id
    let targetIndex = -1
    if (over.type === 'link') {
      const overLink = over.link as Link
      targetGroupID = overLink.group_id
      const rest = sortLinks(links.filter(link => link.group_id === targetGroupID && link.id !== moving.id), 'manual')
      targetIndex = rest.findIndex(link => link.id === overLink.id)
      if (targetIndex < 0) targetIndex = rest.length
    } else if (over.type === 'group-drop') {
      targetGroupID = over.groupID
      targetIndex = links.filter(link => link.group_id === targetGroupID && link.id !== moving.id).length
    } else {
      return
    }
    const targetGroup = flatGroups.find(group => group.id === targetGroupID)
    if (!targetGroup || targetGroup.sort_mode !== 'manual') return
    try {
      // 移动与两端排序由服务端在一个事务内完成。
      await api.post('/api/links/move', { link_id: moving.id, group_id: targetGroupID, target_index: targetIndex })
      invalidate()
    } catch (error) {
      fail(error, '拖拽保存失败')
    }
  }

  return { activeLink, setActiveLink, dragEnd }
}
