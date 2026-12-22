import { useCallback, useEffect, useRef } from 'react'
import { api } from '../../lib/api'
import { normalizePreferences } from '../../lib/preferences'
import type { Preferences, User } from '../../types'
import { useUI } from '../theme/UIProvider'

// usePreferences 统一处理偏好保存：乐观更新、失败回滚、服务端数据归一化。
// 连续快速切换（例如连点两次筛选/折叠）时按顺序串行提交，后一次响应不会覆盖前一次更新的状态。
export function usePreferences(user: User, onUser: (user: User) => void) {
  const { toast } = useUI()
  const latest = useRef(user)
  const chain = useRef<Promise<unknown>>(Promise.resolve())
  useEffect(() => { latest.current = user }, [user])
  const save = useCallback((next: Preferences) => {
    const previous = latest.current
    const normalized = normalizePreferences(next)
    const optimistic: User = { ...previous, preferences: normalized }
    latest.current = optimistic
    onUser(optimistic)
    const task = chain.current.catch(() => undefined).then(async () => {
      try {
        const updated = await api.put<User>('/api/auth/preferences', normalized)
        const merged: User = { ...updated, preferences: normalizePreferences(updated.preferences) }
        latest.current = merged
        onUser(merged)
      } catch (error) {
        // 只有后续没有更新偏好时才回滚，避免失败请求把更新的乐观状态冲掉。
        if (latest.current === optimistic) {
          latest.current = previous
          onUser(previous)
        }
        toast(error instanceof Error ? error.message : '偏好保存失败', 'error')
        throw error
      }
    })
    chain.current = task.catch(() => undefined)
    return task
  }, [onUser, toast])
  return { prefs: normalizePreferences(user.preferences), save }
}