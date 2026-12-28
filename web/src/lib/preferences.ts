import { accentOptions, defaultPreferences, type Accent, type CardView, type Preferences } from '../types'

const cardViews: CardView[] = ['detail', 'compact', 'list']
const accents: Accent[] = accentOptions.map(option => option.value)

// normalizePreferences 是前端最后一道防线：服务端返回的偏好即使异常也不会让页面崩溃。
export function normalizePreferences(raw: unknown): Preferences {
  const source = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const ids = (value: unknown) => (Array.isArray(value) ? value.filter(item => typeof item === 'number' && Number.isFinite(item)) : [])
  const flag = (value: unknown, fallback: boolean) => (typeof value === 'boolean' ? value : fallback)
  const text = (value: unknown, fallback: string) => (typeof value === 'string' ? value : fallback)
  const radius = typeof source.radius === 'number' && Number.isFinite(source.radius) ? Math.min(24, Math.max(8, Math.round(source.radius))) : defaultPreferences.radius
  const view = source.card_view as CardView
  const accent = source.accent as Accent
  return {
    card_view: cardViews.includes(view) ? view : defaultPreferences.card_view,
    accent: accents.includes(accent) ? accent : defaultPreferences.accent,
    collapsed_groups: ids(source.collapsed_groups),
    hidden_shared_groups: ids(source.hidden_shared_groups),
    background: text(source.background, ''),
    show_frequent: flag(source.show_frequent, defaultPreferences.show_frequent),
    dismiss_default_password: flag(source.dismiss_default_password, defaultPreferences.dismiss_default_password),
    confirm_delete: flag(source.confirm_delete, defaultPreferences.confirm_delete),
    radius,
  }
}
