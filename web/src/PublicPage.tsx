import { useEffect, useMemo, useState, type CSSProperties, type MouseEvent } from 'react'
import { Compass, ExternalLink, FolderOpen, Globe2, LogIn, Search, SearchX, Share2, SquareArrowOutUpLeft } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api } from './lib/api'
import type { PublicData, PublicLink } from './types'
import { Badge, Button, EmptyState, Input, Logo, Spinner } from './components/ui'
import { ThemeToggle } from './features/theme/ThemeToggle'
import { useUI } from './features/theme/UIProvider'

import { highlightSegments, matchesLink } from './lib/links'
import { nestedRadius } from './lib/radius'
import { LinkIcon } from './features/links/LinkCard'

function PublicCard({ link, query }: { link: PublicLink; query: string }) {
  // 公开页同样用原生链接，中键 / Ctrl 点击由浏览器处理，普通左键点击才记录访问。
  const visit = () => { void api.post(`/api/public/links/${link.id}/visit`).catch(() => undefined) }
  const click = (event: MouseEvent<HTMLAnchorElement>) => { if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return; visit() }
  const defaultPort = link.url.startsWith('https://') ? '443' : link.url.startsWith('http://') ? '80' : ''
  const hostLabel = link.port && link.port !== defaultPort ? `${link.host}:${link.port}` : link.host
  return <article className="link-card detail">
    <a className="card-main" href={link.url} target="_blank" rel="noopener noreferrer" onClick={click} onAuxClick={event => { if (event.button === 1) visit() }}>
      <span className="link-heading"><LinkIcon link={link} /><span className="link-title"><strong>{highlightSegments(link.title, query).map((segment, index) => segment.hit ? <mark className="hit" key={index}>{segment.text}</mark> : <span key={index}>{segment.text}</span>)}</strong><span><Badge><Globe2 size={11} />公开</Badge></span></span><ExternalLink size={16} /></span>
      <span className="full-url">{link.url}</span>
      <span className="source-tags"><Badge><Globe2 size={11} />{hostLabel}</Badge></span>
      {link.remark && <span className="remark">{link.remark}</span>}
    </a>
  </article>
}

export function PublicPage({ onLogin, onBack }: { onLogin?: () => void; onBack?: () => void }) {
  const { data, isLoading, error } = useQuery({ queryKey: ['public'], queryFn: () => api.get<PublicData>('/api/public/links') })
  const [query, setQuery] = useState(''); const { setAccent, setRadius, radius } = useUI()
  // 公开页分组容器与工作区一致：R=1.25×radius；桌面 d=17，窄屏内边距 12 时 d=13，卡片与图标分别计算。
  const outerRadius = radius * 1.25
  const cardWide = nestedRadius(outerRadius, radius, 17)
  const cardNarrow = nestedRadius(outerRadius, radius, 13)
  const groupStyle = {
    '--radius-nested-wide': `${cardWide}px`,
    '--radius-nested-narrow': `${cardNarrow}px`,
    '--radius-card-icon-wide': `${nestedRadius(cardWide, radius * 0.45, 14, 40)}px`,
    '--radius-card-icon-narrow': `${nestedRadius(cardNarrow, radius * 0.45, 14, 40)}px`,
  } as CSSProperties
  useEffect(() => { if (data) { setAccent(data.preferences.accent || 'blue'); setRadius(data.preferences.radius || 20) } }, [data, setAccent, setRadius])
  const groups = useMemo(() => data?.groups.map(item => ({ ...item, links: item.links.filter(link => matchesLink(link, query, 'all')) })).filter(item => item.links.length) || [], [data, query])
  return <><div className="page-background" style={data?.preferences.background ? { backgroundImage: `url(/files/${data.preferences.background})` } : undefined} /><div className="ambient" /><header className="public-header glass"><Logo title={data?.settings.site_title || 'Navi'} logo={data?.settings.site_logo} /><div className="inline"><ThemeToggle />{onBack && <Button variant="secondary" onClick={onBack}><SquareArrowOutUpLeft size={16} /> 我的导航</Button>}{onLogin && <Button onClick={onLogin}><LogIn size={16} /> 登录</Button>}</div></header><main className="public-main"><section className="public-hero"><p className="eyebrow"><Share2 size={14} />团队共享的网址，都在这里</p><h1>{data?.settings.welcome_text || '把常用的网站，放在一个地方。'}</h1><p><strong>{data?.settings.site_description || '离线优先的团队导航'}</strong><span>无需登录即可浏览公开内容。搜索只查找本站卡片，不会访问互联网。</span></p><div className="search-box public-search"><Search size={19} /><Input value={query} onChange={e => setQuery(e.target.value)} placeholder="搜索公开卡片的标题、网址、备注或域名" aria-label="搜索公开卡片" /></div></section>{isLoading ? <Spinner /> : error ? <EmptyState title="公开内容加载失败" description={error.message} /> : groups.length === 0 ? <EmptyState icon={<SearchX size={28} />} title={query ? '没有符合条件的卡片' : '还没有公开卡片'} description={query ? '试试其他关键词。' : '登录后将卡片设为公开，即可在这里展示。'} /> : <div className="public-groups">{groups.map(({ group, owner, links }) => <section className="group-section public-group" key={`${owner.id}-${group.id}`} style={groupStyle}><div className="group-title"><div><h2><FolderOpen size={20} />{group.name}</h2><p>{owner.display_name} · {links.length} 张卡片</p></div></div><div className="link-grid">{links.map(link => <PublicCard link={link} query={query} key={link.id} />)}</div></section>)}</div>}</main><footer className="public-footer"><Compass size={14} />{data?.settings.site_title || 'Navi'} · {data?.settings.site_description || '离线优先的团队导航'}</footer></>
}