import { describe, expect, it } from 'vitest'
import { normalizePreferences } from './preferences'
import { defaultPreferences } from '../types'

describe('normalizePreferences', () => {
  it('falls back to defaults for missing or wrong types', () => {
    expect(normalizePreferences(undefined)).toEqual(defaultPreferences)
    expect(normalizePreferences({ card_view: 'list' }).card_view).toBe('list')
    expect(normalizePreferences({ card_view: 'grid' }).card_view).toBe('detail')
    // 已下线的「图标」视图应回退到默认视图，不能返回失效值。
    expect(normalizePreferences({ card_view: 'icon' }).card_view).toBe('detail')
    expect(normalizePreferences({ accent: 'black' }).accent).toBe('blue')
    expect(normalizePreferences({ show_frequent: 'yes' }).show_frequent).toBe(true)
    expect('show_recent' in normalizePreferences({ show_recent: false })).toBe(false)
    expect(normalizePreferences({ confirm_delete: 'no' }).confirm_delete).toBe(true)
    expect(normalizePreferences({ collapsed_groups: 'x' }).collapsed_groups).toEqual([])
    expect(normalizePreferences({ collapsed_groups: [1, '2', 3] }).collapsed_groups).toEqual([1, 3])
    expect(normalizePreferences({ radius: 999 }).radius).toBe(24)
    expect(normalizePreferences({ radius: 1 }).radius).toBe(8)
  })

  it('keeps valid values untouched', () => {
    for (const value of ['blue', 'violet', 'green', 'orange', 'rose', 'red', 'pink', 'lime', 'teal', 'cyan', 'indigo', 'magenta']) {
      expect(normalizePreferences({ accent: value }).accent).toBe(value)
    }
    const prefs = normalizePreferences({ card_view: 'compact', accent: 'rose', background: 'a.png', radius: 20, hidden_shared_groups: [4, 5], confirm_delete: false })
    expect(prefs.card_view).toBe('compact')
    expect(prefs.accent).toBe('rose')
    expect(prefs.background).toBe('a.png')
    expect(prefs.radius).toBe(20)
    expect(prefs.hidden_shared_groups).toEqual([4, 5])
    expect(prefs.confirm_delete).toBe(false)
  })
})
