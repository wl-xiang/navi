import { useCallback } from 'react'
import { api } from '../../lib/api'
import { normalizePreferences } from '../../lib/preferences'
import type { Preferences, User } from '../../types'
import { useUI } from '../theme/UIProvider'

// usePreferences 统一处理偏好保存：乐观更新、失败回滚、服务端数据归一化。
export function usePreferences(user: User, onUser: (user: User) => void) {
  const { toast } = useUI()
  const prefs = normalizePreferences(user.preferences)
  const save = useCallback(async (next: Preferences) => {
    const previous = user
    onUser({ ...user, preferences: normalizePreferences(next) })
    try {
      const updated = await api.put<User>('/api/auth/preferences', normalizePreferences(next))
      onUser({ ...updated, preferences: normalizePreferences(updated.preferences) })
    } catch (error) {
      onUser(previous)
      toast(error instanceof Error ? error.message : '偏好保存失败', 'error')
      throw error
    }
  }, [user, onUser, toast])
  return { prefs, save }
}
