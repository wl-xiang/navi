import { describe, expect, it } from 'vitest'
import { iconCharacter, letterColor, highlightSegments, matchesLink, sortLinks } from './links'
import type { Link } from '../types'

const link = (patch: Partial<Link>): Link => ({ id: 1, user_id: 1, group_id: 1, title: 'GitHub 文档', url: 'https://docs.github.com/actions', alt_url: '', origin: 'https://docs.github.com', host: 'docs.github.com', port: '443', domain: 'github.com', remark: '持续集成', visibility: 'private', icon_source: 'letter', icon_key: '', icon_url: '', fetch_state: 'done', click_count: 0, last_opened_at: '', check_state: 'unknown', checked_at: '', sort_key: 1024, created_at: '2026-01-01', updated_at: '2026-01-01', ...patch })
describe('link filtering and sorting', () => {
  it('searches title, URL, remark and domain immediately', () => { expect(matchesLink(link({}), 'actions', 'all')).toBe(true); expect(matchesLink(link({}), '持续集成', 'all')).toBe(true); expect(matchesLink(link({}), '不存在的词', 'all')).toBe(false) })
  it('also matches alternate URL and the owning group name', () => { expect(matchesLink(link({ alt_url: 'https://example.org/backup' }), 'backup', 'all')).toBe(true); expect(matchesLink(link({}), '开发工具', 'all', '开发工具')).toBe(true); expect(matchesLink(link({}), '开发工具', 'all', '')).toBe(false) })
  it('splits matched text for highlighting without losing case', () => { expect(highlightSegments('GitHub 文档', 'hub')).toEqual([{ text: 'Git', hit: false }, { text: 'Hub', hit: true }, { text: ' 文档', hit: false }]); expect(highlightSegments('无关键词', '')).toEqual([{ text: '无关键词', hit: false }]) })
  it('filters visibility, shared and invalid states', () => { expect(matchesLink(link({ visibility: 'public' }), '', 'public')).toBe(true); expect(matchesLink(link({ shared: true }), '', 'shared')).toBe(true); expect(matchesLink(link({ check_state: 'unreachable' }), '', 'invalid')).toBe(true); expect(matchesLink(link({}), '', 'invalid')).toBe(false) })
  it('sorts without losing manual order semantics', () => { const items = [link({ id: 1, title: 'B', click_count: 2 }), link({ id: 2, title: 'A', click_count: 8 })]; expect(sortLinks(items, 'name')[0].id).toBe(2); expect(sortLinks(items, 'clicks')[0].id).toBe(2); expect(items[0].id).toBe(1) })
  it('uses the first title character only when title source is selected', () => { expect(iconCharacter(link({ title: '百度', icon_source: 'title' }))).toBe('百'); expect(iconCharacter(link({ title: '百度', domain: 'bing.com', icon_source: 'letter' }))).toBe('B') })
  it('has stable deterministic letter colors', () => { expect(letterColor('github.com')).toBe(letterColor('github.com')); expect(letterColor('github.com')).toBeGreaterThanOrEqual(0) })
})
