// Filled-track progress fallback for browsers without `accent-color` support
// (Chrome <93). Native accent-color paints the filled portion of range tracks in
// modern Chrome; there a range input only needs `var(--primary)` as accent-color
// and this module never runs.

export function computeRangeProgress(value: number, min: number, max: number): number {
  if (!Number.isFinite(value) || !Number.isFinite(min) || !Number.isFinite(max) || max <= min) return 0
  const pct = ((value - min) / (max - min)) * 100
  return Math.round(Math.min(100, Math.max(0, pct)) * 100) / 100
}

function syncRange(el: HTMLInputElement) {
  const lo = el.min !== '' && Number.isFinite(Number(el.min)) ? Number(el.min) : 0
  const hi = el.max !== '' && Number.isFinite(Number(el.max)) ? Number(el.max) : 100
  const pct = computeRangeProgress(el.valueAsNumber, lo, hi)
  el.style.setProperty('--range-progress', `${pct}%`)
}

function syncAll(doc: Document) {
  doc.querySelectorAll<HTMLInputElement>('input[type="range"]').forEach(syncRange)
}

export function installRangeProgressFallback(doc: Document = document): boolean {
  const supported = typeof CSS !== 'undefined' && typeof CSS.supports === 'function' && CSS.supports('accent-color', 'red')
  if (supported || doc.documentElement.dataset.rangeProgressBound === '1') return false
  doc.documentElement.dataset.rangeProgressBound = '1'

  const onEvent = (e: Event) => {
    const t = e.target
    if (t instanceof HTMLInputElement && t.type === 'range') syncRange(t)
  }
  doc.addEventListener('input', onEvent, true)
  doc.addEventListener('change', onEvent, true)

  let scheduled = false
  const scheduleSync = () => {
    if (scheduled) return
    scheduled = true
    setTimeout(() => { scheduled = false; syncAll(doc) }, 0)
  }
  doc.addEventListener('DOMContentLoaded', scheduleSync, { once: true })
  window.addEventListener('load', scheduleSync)
  if (typeof MutationObserver === 'function') {
    const mo = new MutationObserver(scheduleSync)
    mo.observe(doc.documentElement, { childList: true, subtree: true })
  }
  scheduleSync()
  return true
}
