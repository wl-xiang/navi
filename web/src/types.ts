export type CardView = 'detail' | 'compact' | 'list'
export type Visibility = 'private' | 'grouped' | 'public'
export type Accent = 'blue' | 'violet' | 'green' | 'orange' | 'rose' | 'red' | 'pink' | 'lime' | 'teal' | 'cyan' | 'indigo' | 'magenta'
// accentOptions 按色环顺序排列（玫红→红→橙→绿→青→蓝→紫→洋红），与设置面板圆点顺序一致。
export const accentOptions: { value: Accent; label: string }[] = [
  { value: 'rose', label: '玫红' },
  { value: 'red', label: '正红' },
  { value: 'orange', label: '橙色' },
  { value: 'lime', label: '青柠绿' },
  { value: 'green', label: '翠绿' },
  { value: 'teal', label: '孔雀青' },
  { value: 'cyan', label: '电光青' },
  { value: 'blue', label: '高饱和蓝' },
  { value: 'indigo', label: '靛蓝' },
  { value: 'violet', label: '紫色' },
  { value: 'magenta', label: '洋红' },
  { value: 'pink', label: '霓虹粉' },
]
export interface Preferences { card_view: CardView; accent: Accent; collapsed_groups: number[]; hidden_shared_groups: number[]; background: string; show_frequent: boolean; dismiss_default_password: boolean; confirm_delete: boolean; radius: number }
export interface User { id: number; username: string; display_name: string; role: 'admin' | 'user'; disabled: boolean; password_is_default: boolean; preferences: Preferences; created_at: string }
// UserSummary 是服务端对外返回的最小用户信息。
export interface UserSummary { id: number; username: string; display_name: string }
export interface Group { id: number; user_id: number; name: string; sort_key: number; columns: number; parent_id: number; sort_mode: 'manual' | 'name' | 'clicks' | 'recent'; created_at: string; updated_at: string; shared?: boolean; owner_name?: string; link_count: number; children?: Group[] }
export interface Link { id: number; user_id: number; group_id: number; title: string; url: string; alt_url: string; origin: string; host: string; port: string; domain: string; remark: string; visibility: Visibility; icon_source: string; icon_key: string; icon_url: string; fetch_state: string; click_count: number; last_opened_at: string; check_state: 'unknown' | 'ok' | 'not_found' | 'unreachable'; checked_at: string; latency_ms: number; sort_key: number; created_at: string; updated_at: string; favorite: boolean; shared?: boolean; group_name?: string }
export interface SharedGroup { group: Group; owner: UserSummary; links: Link[] }
export interface SiteSettings { site_title: string; site_logo: string; site_favicon: string; site_description: string; welcome_text: string }
// PublicPreferences 只包含公开页允许读取的外观字段。
export interface PublicPreferences { accent: Accent; radius: number; background: string }
// 公开接口只下发最小字段，不含归属用户、访问统计与排序键等内部信息。
export interface PublicLink { id: number; group_id: number; title: string; url: string; alt_url: string; origin: string; host: string; port: string; domain: string; remark: string; icon_source: string; icon_key: string; icon_url: string; fetch_state: string; created_at: string }
export interface PublicGroupInfo { id: number; name: string; parent_id: number }
export interface PublicOwner { id: number; display_name: string }
export interface PublicGroup { group: PublicGroupInfo; owner: PublicOwner; links: PublicLink[] }
export interface PublicData { groups: PublicGroup[]; settings: SiteSettings; preferences: PublicPreferences }
export interface IconItem { id: string; name: string; keywords: string[]; category: string }
export interface TrashItem { id: number; kind: 'group' | 'link'; name: string; group_name?: string; deleted_at: string; days_left: number }
export const defaultPreferences: Preferences = { card_view: 'detail', accent: 'blue', collapsed_groups: [], hidden_shared_groups: [], background: '', show_frequent: true, dismiss_default_password: false, confirm_delete: true, radius: 20 }
