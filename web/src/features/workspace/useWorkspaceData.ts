import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../lib/api'
import type { Group, Link, SharedGroup, SiteSettings } from '../../types'

export type GroupsResponse = { owned: Group[]; shared: SharedGroup[] }

// useWorkspaceData 统一管理工作区的服务端数据与派生视图。
export function useWorkspaceData() {
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: () => api.get<GroupsResponse>('/api/groups') })
  const linksQuery = useQuery({ queryKey: ['links'], queryFn: () => api.get<Link[]>('/api/links') })
  const settingsQuery = useQuery({ queryKey: ['settings'], queryFn: () => api.get<SiteSettings>('/api/settings') })
  const groups = useMemo(() => groupsQuery.data?.owned || [], [groupsQuery.data])
  const shared = useMemo(() => groupsQuery.data?.shared || [], [groupsQuery.data])
  const links = useMemo(() => linksQuery.data || [], [linksQuery.data])
  const flatGroups = useMemo(() => groups.flatMap(group => [group, ...(group.children || [])]), [groups])
  return { groupsQuery, linksQuery, settingsQuery, groups, shared, links, flatGroups }
}
