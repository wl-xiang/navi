import type { Link } from '../types'

// SearchableLink 是搜索与筛选需要的最小字段集合，公开页的精简卡片也能直接复用。
export interface SearchableLink { title: string; url: string; alt_url?: string; remark: string; domain: string; shared?: boolean; favorite?: boolean; check_state?: string; visibility?: string }

// extra 用来传入卡片所属分组名等关联信息；alt_url 同样参与搜索，避免备用地址被漏掉。
export function matchesLink(link: SearchableLink, query: string, filter: string, extra = '') {
  const keyword = query.trim().toLocaleLowerCase()
  const haystack = `${link.title} ${link.url} ${link.alt_url || ''} ${link.remark} ${link.domain} ${extra}`.toLocaleLowerCase()
  if (keyword && !haystack.includes(keyword)) return false
  if (filter === 'all' || filter === 'shared') return filter === 'all' || !!link.shared
  if (filter === 'favorite') return !!link.favorite
  if (filter === 'invalid') return link.check_state === 'not_found' || link.check_state === 'unreachable'
  return link.visibility === filter
}
// latencyTone 按延迟分档着色：≤100ms 快、≤300ms 中、>300ms 慢，失败单独一档。
export type LatencyTone = 'fast' | 'medium' | 'slow' | 'failed'
export function latencyTone(link: Pick<Link, 'check_state' | 'latency_ms'>): LatencyTone | null {
  if (link.check_state === 'not_found' || link.check_state === 'unreachable') return 'failed'
  if (link.check_state !== 'ok' || !Number.isFinite(link.latency_ms) || link.latency_ms < 0) return null
  if (link.latency_ms <= 100) return 'fast'
  if (link.latency_ms <= 300) return 'medium'
  return 'slow'
}
// highlightSegments 把命中关键词的片段拆出来，供卡片标题用 <mark> 高亮。
export function highlightSegments(text: string, query: string) {
  const keyword = query.trim()
  if (!keyword) return [{ text, hit: false }]
  const lowerText = text.toLocaleLowerCase(), lowerQuery = keyword.toLocaleLowerCase()
  const parts: { text: string; hit: boolean }[] = []
  let cursor = 0
  while (cursor < text.length) {
    const index = lowerText.indexOf(lowerQuery, cursor)
    if (index < 0) { parts.push({ text: text.slice(cursor), hit: false }); break }
    if (index > cursor) parts.push({ text: text.slice(cursor, index), hit: false })
    parts.push({ text: text.slice(index, index + keyword.length), hit: true })
    cursor = index + keyword.length
  }
  return parts.length ? parts : [{ text, hit: false }]
}
export function sortLinks(links: Link[], mode: string) {
  return [...links].sort((a, b) => mode === 'name' ? a.title.localeCompare(b.title, 'zh-CN') : mode === 'clicks' ? b.click_count - a.click_count : mode === 'recent' ? b.created_at.localeCompare(a.created_at) : a.sort_key - b.sort_key)
}
export function iconCharacter(link: Pick<Link, 'title' | 'icon_source' | 'domain'>) { const source = link.icon_source === 'title' ? link.title.trim() : link.domain.trim(); return Array.from(source)[0]?.toUpperCase() || '•' }
export function letterColor(domain: string) { let hash = 0; for (const char of domain) hash = (hash * 31 + char.codePointAt(0)!) | 0; return Math.abs(hash) % 360 }
export function formatDate(value: string) { if (!value) return '—'; return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value)) }
export function downloadUrl(path: string, filename: string) { const anchor = document.createElement('a'); anchor.href = path; anchor.download = filename; document.body.appendChild(anchor); anchor.click(); anchor.remove() }
