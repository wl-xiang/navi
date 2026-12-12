import type { Link } from '../types'

export function matchesLink(link: Link, query: string, filter: string) {
  const haystack = `${link.title} ${link.url} ${link.remark} ${link.domain}`.toLocaleLowerCase()
  if (query && !haystack.includes(query.trim().toLocaleLowerCase())) return false
  if (filter === 'all' || filter === 'shared') return filter === 'all' || !!link.shared
  if (filter === 'invalid') return link.check_state === 'not_found' || link.check_state === 'unreachable'
  return link.visibility === filter
}
export function sortLinks(links: Link[], mode: string) {
  return [...links].sort((a, b) => mode === 'name' ? a.title.localeCompare(b.title, 'zh-CN') : mode === 'clicks' ? b.click_count - a.click_count : mode === 'recent' ? b.created_at.localeCompare(a.created_at) : a.sort_key - b.sort_key)
}
export function iconCharacter(link: Link) { const source = link.icon_source === 'title' ? link.title.trim() : link.domain.trim(); return Array.from(source)[0]?.toUpperCase() || '•' }
export function letterColor(domain: string) { let hash = 0; for (const char of domain) hash = (hash * 31 + char.codePointAt(0)!) | 0; return Math.abs(hash) % 360 }
export function formatDate(value: string) { if (!value) return '—'; return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value)) }
export function downloadUrl(path: string, filename: string) { const anchor = document.createElement('a'); anchor.href = path; anchor.download = filename; document.body.appendChild(anchor); anchor.click(); anchor.remove() }
