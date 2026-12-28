import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import type { Accent } from '../../types'
import { nestedRadius, normalizeRadius } from '../../lib/radius'

type Theme = 'system' | 'light' | 'dark'
type Toast = { id: number; message: string; kind: 'success' | 'error'; action?: { label: string; run: () => void } }
type UIContextValue = { theme: Theme; setTheme: (theme: Theme) => void; accent: Accent; setAccent: (accent: Accent) => void; radius: number; setRadius: (radius: number) => void; toast: (message: string, kind?: 'success' | 'error', action?: Toast['action']) => void }
const UIContext = createContext<UIContextValue | null>(null)
export function useUI() { const value = useContext(UIContext); if (!value) throw new Error('useUI must be used within UIProvider'); return value }

export function UIProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => (localStorage.getItem('navi-theme') as Theme) || 'system')
  const [accent, setAccent] = useState<Accent>('blue')
  const [radius, setRadiusState] = useState(() => { const saved = Number(localStorage.getItem('navi-radius')); return localStorage.getItem('navi-radius') === null ? 20 : normalizeRadius(saved) })
  const [toasts, setToasts] = useState<Toast[]>([])
  useEffect(() => {
    const apply = () => {
      const dark = theme === 'dark' || (theme === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
      document.documentElement.classList.toggle('dark', dark)
      document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
      // 移动端浏览器地址栏颜色跟随主题，避免深色页面顶着一条浅色状态栏。
      let meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
      if (!meta) { meta = document.createElement('meta'); meta.name = 'theme-color'; document.head.append(meta) }
      meta.content = dark ? '#14131d' : '#f7f7fb'
    }
    apply(); localStorage.setItem('navi-theme', theme)
    const media = matchMedia('(prefers-color-scheme: dark)'); if (media.addEventListener) { media.addEventListener('change', apply); return () => media.removeEventListener('change', apply) } media.addListener(apply); return () => media.removeListener(apply)
  }, [theme])
  useEffect(() => { document.documentElement.dataset.accent = accent }, [accent])
  const setRadius = useCallback((value: number) => setRadiusState(normalizeRadius(value)), [])
  // 全局嵌套圆角统一按设计公式计算：外圆角 R、描边+内间距 d、子组件独立圆角 B，随 --radius 一起更新。
  useEffect(() => {
    const root = document.documentElement
    const sm = radius * 0.625
    const xs = radius * 0.45
    root.style.setProperty('--radius', `${radius}px`)
    root.style.setProperty('--radius-menu-item', `${nestedRadius(sm, sm, 7)}px`) // 菜单描边 1 + 内边距 6
    root.style.setProperty('--radius-input-file', `${nestedRadius(sm, xs, 6)}px`) // 输入框描边 1 + 内边距 5
    root.style.setProperty('--radius-banner-control', `${nestedRadius(radius, sm, 17)}px`) // 提示条描边 1 + 左右内边距 16
    root.style.setProperty('--radius-toolbar-control', `${nestedRadius(radius, sm, 13)}px`) // 批量工具栏描边 1 + 左右内边距 12
    root.style.setProperty('--radius-card-icon-base', `${nestedRadius(radius, xs, 14, 40)}px`) // 独立卡片：描边 1 + 内边距 13
    root.style.setProperty('--radius-card-action-base', `${nestedRadius(radius, sm, 7)}px`) // 卡片底部操作：描边 1 + 内边距 6
    localStorage.setItem('navi-radius', String(radius))
  }, [radius])
  const toast = (message: string, kind: 'success' | 'error' = 'success', action?: Toast['action']) => { const id = Date.now() + Math.random(); setToasts(items => [...items, { id, message, kind, action }]); window.setTimeout(() => setToasts(items => items.filter(item => item.id !== id)), action ? 5000 : 3500) }
  return <UIContext.Provider value={{ theme, setTheme: setThemeState, accent, setAccent, radius, setRadius, toast }}>
    {children}
    <div className="toast-stack" aria-live="polite">{toasts.map(item => <div className={`toast ${item.kind}`} key={item.id}><span>{item.message}</span>{item.action && <button onClick={() => { item.action!.run(); setToasts(items => items.filter(entry => entry.id !== item.id)) }}>{item.action.label}</button>}<button aria-label="关闭提示" onClick={() => setToasts(items => items.filter(entry => entry.id !== item.id))}>×</button></div>)}</div>
  </UIContext.Provider>
}
