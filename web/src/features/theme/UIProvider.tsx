import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import type { Accent } from '../../types'
import { normalizeRadius } from '../../lib/radius'

type Theme = 'system' | 'light' | 'dark'
type Toast = { id: number; message: string; kind: 'success' | 'error'; action?: { label: string; run: () => void } }
type UIContextValue = { theme: Theme; setTheme: (theme: Theme) => void; accent: Accent; setAccent: (accent: Accent) => void; radius: number; setRadius: (radius: number) => void; toast: (message: string, kind?: 'success' | 'error', action?: Toast['action']) => void }
const UIContext = createContext<UIContextValue | null>(null)
export function useUI() { const value = useContext(UIContext); if (!value) throw new Error('useUI must be used within UIProvider'); return value }

export function UIProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => (localStorage.getItem('navi-theme') as Theme) || 'system')
  const [accent, setAccent] = useState<Accent>('blue')
  const [radius, setRadiusState] = useState(() => { const saved = Number(localStorage.getItem('navi-radius')); return localStorage.getItem('navi-radius') === null ? 16 : normalizeRadius(saved) })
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
    const media = matchMedia('(prefers-color-scheme: dark)'); media.addEventListener('change', apply); return () => media.removeEventListener('change', apply)
  }, [theme])
  useEffect(() => { document.documentElement.dataset.accent = accent }, [accent])
  const setRadius = useCallback((value: number) => setRadiusState(normalizeRadius(value)), [])
  useEffect(() => { document.documentElement.style.setProperty('--radius', `${radius}px`); localStorage.setItem('navi-radius', String(radius)) }, [radius])
  const toast = (message: string, kind: 'success' | 'error' = 'success', action?: Toast['action']) => { const id = Date.now() + Math.random(); setToasts(items => [...items, { id, message, kind, action }]); window.setTimeout(() => setToasts(items => items.filter(item => item.id !== id)), action ? 5000 : 3500) }
  return <UIContext.Provider value={{ theme, setTheme: setThemeState, accent, setAccent, radius, setRadius, toast }}>
    {children}
    <div className="toast-stack" aria-live="polite">{toasts.map(item => <div className={`toast ${item.kind}`} key={item.id}><span>{item.message}</span>{item.action && <button onClick={() => { item.action!.run(); setToasts(items => items.filter(entry => entry.id !== item.id)) }}>{item.action.label}</button>}<button aria-label="关闭提示" onClick={() => setToasts(items => items.filter(entry => entry.id !== item.id))}>×</button></div>)}</div>
  </UIContext.Provider>
}
