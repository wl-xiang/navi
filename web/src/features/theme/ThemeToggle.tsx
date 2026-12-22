import { Monitor, Moon, Sun } from 'lucide-react'
import { useUI } from './UIProvider'

const nextTheme = { system: 'light', light: 'dark', dark: 'system' } as const
const themeLabel = { system: '跟随系统', light: '浅色', dark: '深色' } as const

// ThemeToggle 在任意页面都可一键切换主题：跟随系统 → 浅色 → 深色 → 跟随系统。
export function ThemeToggle({ className = 'icon-button' }: { className?: string }) {
  const { theme, setTheme } = useUI()
  const Icon = theme === 'dark' ? Moon : theme === 'light' ? Sun : Monitor
  return <button type="button" className={className} onClick={() => setTheme(nextTheme[theme])} aria-label={`切换主题（当前：${themeLabel[theme]}）`} title={`主题：${themeLabel[theme]}，点击切换`}><Icon size={18} /></button>
}