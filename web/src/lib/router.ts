// 轻量路由：把视图状态和地址栏绑定，浏览器前进后退可以直接回到对应页面。
const listeners = new Set<(path: string) => void>()

export function currentPath() {
  return typeof location === 'undefined' ? '/' : location.pathname
}

export function subscribePath(listener: (path: string) => void) {
  listeners.add(listener)
  const onPop = () => listener(currentPath())
  window.addEventListener('popstate', onPop)
  return () => {
    listeners.delete(listener)
    window.removeEventListener('popstate', onPop)
  }
}

export function navigate(path: string, replace = false) {
  if (replace) history.replaceState({}, '', path)
  else history.pushState({}, '', path)
  const next = currentPath()
  listeners.forEach(listener => listener(next))
}
