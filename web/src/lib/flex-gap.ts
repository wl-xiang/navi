// Runtime flex-gap polyfill for browsers that support CSS grid `gap` but ignore
// flex `gap` (e.g. Chromium 84.0.4147 early builds). Activated ONLY when a real
// DOM layout probe proves flex `gap` is ignored, so modern browsers keep native
// rendering and completely untouched inline/computed styles.

export type GapBox = { left: number; top: number; right: number; bottom: number }
export type GapDelta = { marginLeft: number; marginTop: number; marginRight: number; marginBottom: number }

type IndexedBox = { index: number; box: GapBox }
type AutoFlags = { ml: boolean; mr: boolean; mt: boolean; mb: boolean }

function emptyDelta(): GapDelta {
  return { marginLeft: 0, marginTop: 0, marginRight: 0, marginBottom: 0 }
}

function groupLines(items: IndexedBox[], horizontal: boolean, singleLine: boolean): IndexedBox[][] {
  if (singleLine) return items.length ? [items] : []
  const lines: IndexedBox[][] = []
  const extents: { min: number; max: number }[] = []
  const sorted = [...items].sort((a, b) => horizontal ? a.box.top - b.box.top : a.box.left - b.box.left)
  for (const item of sorted) {
    const start = horizontal ? item.box.top : item.box.left
    const end = horizontal ? item.box.bottom : item.box.right
    let placed = false
    for (let i = 0; i < lines.length; i++) {
      if (start < extents[i].max - 1 && end > extents[i].min + 1) {
        lines[i].push(item)
        extents[i].min = Math.min(extents[i].min, start)
        extents[i].max = Math.max(extents[i].max, end)
        placed = true
        break
      }
    }
    if (!placed) {
      lines.push([item])
      extents.push({ min: start, max: end })
    }
  }
  lines.sort((a, b) => {
    const ma = horizontal ? Math.min(...a.map(i => i.box.top)) : Math.min(...a.map(i => i.box.left))
    const mb = horizontal ? Math.min(...b.map(i => i.box.top)) : Math.min(...b.map(i => i.box.left))
    return ma - mb
  })
  return lines
}

function round2(n: number): number {
  return Math.round(n * 100) / 100
}

// Pure additive geometry model: CSS `gap` inserts fixed gutters between items
// without subtracting existing margins or relying on base flex free-space layout
// (which breaks on overflowing `flex:none` rows or `flex:1` spacers). Items with
// `margin-left:auto` keep their `auto` keyword untouched; their slot's extra
// fixed gutter is applied to the previous item's `margin-right`, which flex
// auto-margin resolution absorbs identically to native `column-gap`.
export function computeGapDeltas(
  boxes: GapBox[],
  rowGap: number,
  colGap: number,
  direction: string,
  wrap: string,
  autoFlags?: AutoFlags[],
  canReceiveLeading?: boolean[],
): GapDelta[] {
  const deltas: GapDelta[] = boxes.map(emptyDelta)
  if ((rowGap === 0 && colGap === 0) || boxes.length < 2) return deltas
  const isRow = direction.startsWith('row')
  const wrapReverse = wrap.includes('reverse')

  if (isRow) {
    const lines = groupLines(boxes.map((box, index) => ({ index, box })), true, wrap === 'nowrap')
    for (const line of lines) {
      const byX = [...line].sort((a, b) => direction === 'row-reverse' ? b.box.left - a.box.left : a.box.left - b.box.left)
      for (let i = 1; i < byX.length; i++) {
        const prevIdx = byX[i - 1].index
        const curIdx = byX[i].index
        if (canReceiveLeading && !canReceiveLeading[curIdx]) {
          // Bare text node forms an anonymous flex item: place its slot gutter on
          // the preceding element item's margin-right (no DOM wrapping needed).
          if (canReceiveLeading[prevIdx]) deltas[prevIdx].marginRight += colGap
        } else if (autoFlags?.[curIdx]?.ml) {
          // Leave cur margin-left: auto intact; compensate on prev margin-right.
          if (!autoFlags?.[prevIdx]?.mr) deltas[prevIdx].marginRight += colGap
        } else {
          deltas[curIdx].marginLeft += colGap
        }
      }
    }
    if (wrap !== 'nowrap' && lines.length > 1) {
      for (let i = 1; i < lines.length; i++) {
        for (const item of lines[i]) {
          if (wrapReverse) deltas[item.index].marginBottom += rowGap
          else deltas[item.index].marginTop += rowGap
        }
      }
    }
    return deltas
  }

  const columns = groupLines(boxes.map((box, index) => ({ index, box })), false, wrap === 'nowrap')
  for (const col of columns) {
    const byY = [...col].sort((a, b) => direction === 'column-reverse' ? b.box.top - a.box.top : a.box.top - b.box.top)
    for (let i = 1; i < byY.length; i++) {
      const prevIdx = byY[i - 1].index
      const curIdx = byY[i].index
      if (autoFlags?.[curIdx]?.mt) {
        if (!autoFlags?.[prevIdx]?.mb) deltas[prevIdx].marginBottom += rowGap
      } else {
        deltas[curIdx].marginTop += rowGap
      }
    }
  }
  if (wrap !== 'nowrap' && columns.length > 1) {
    for (let i = 1; i < columns.length; i++) {
      for (const item of columns[i]) deltas[item.index].marginLeft += colGap
    }
  }
  return deltas
}

type StyleElement = HTMLElement | SVGElement
type OriginalInlineMargins = { top: string; right: string; bottom: string; left: string }

function asStyleElement(el: Element): StyleElement | null {
  return el instanceof HTMLElement || el instanceof SVGElement ? el : null
}

function readInlineMargins(el: StyleElement): OriginalInlineMargins {
  return { top: el.style.marginTop, right: el.style.marginRight, bottom: el.style.marginBottom, left: el.style.marginLeft }
}

function writeProp(el: StyleElement, prop: string, value: string) {
  if (value) el.style.setProperty(prop, value)
  else el.style.removeProperty(prop)
}

function writeInlineMargins(el: StyleElement, m: OriginalInlineMargins) {
  writeProp(el, 'margin-top', m.top)
  writeProp(el, 'margin-right', m.right)
  writeProp(el, 'margin-bottom', m.bottom)
  writeProp(el, 'margin-left', m.left)
}

export function supportsFlexGap(doc: Document): boolean {
  try {
    if (!doc.body) return true
    const container = doc.createElement('div')
    container.style.cssText = 'position:absolute;left:-9999px;top:0;display:flex;flex-direction:row;gap:1px;visibility:hidden;pointer-events:none;'
    const a = doc.createElement('div')
    const b = doc.createElement('div')
    a.style.cssText = b.style.cssText = 'width:10px;height:10px;flex:none;'
    container.appendChild(a)
    container.appendChild(b)
    doc.body.appendChild(container)
    const gap = b.getBoundingClientRect().left - a.getBoundingClientRect().right
    doc.body.removeChild(container)
    return Math.abs(gap - 1) < 0.05
  } catch {
    return true
  }
}

function collectFlexSelectors(doc: Document): string[] {
  const out = new Set<string>()
  for (const sheet of Array.from(doc.styleSheets)) {
    try {
      const walk = (rules: CSSRuleList) => {
        for (const r of Array.from(rules)) {
          const style = (r as CSSStyleRule).style
          if (style && (style.display === 'flex' || style.display === 'inline-flex')) {
            const sel = (r as CSSStyleRule).selectorText
            if (sel && !sel.includes(':focus') && !sel.includes(':hover') && !sel.includes('::-')) out.add(sel)
          }
          if ((r as CSSGroupingRule).cssRules) walk((r as CSSGroupingRule).cssRules)
        }
      }
      walk(sheet.cssRules)
    } catch { /* ignore cross-origin sheets */ }
  }
  return Array.from(out)
}

type AutoMarginRule = { sel: string; set: Partial<Record<'ml' | 'mr' | 'mt' | 'mb', boolean>> }

function splitTopLevelSpace(text: string): string[] {
  const tokens: string[] = []
  let cur = '', depth = 0
  for (const ch of text.trim()) {
    if (ch === '(') depth++
    if (ch === ')') depth = Math.max(0, depth - 1)
    if (/\s/.test(ch) && depth === 0) {
      if (cur) { tokens.push(cur); cur = '' }
    } else cur += ch
  }
  if (cur) tokens.push(cur)
  return tokens
}

function collectAutoMarginRules(doc: Document): AutoMarginRule[] {
  const rules: AutoMarginRule[] = []
  const pushStyle = (sel: string, style: CSSStyleDeclaration) => {
    const set: AutoMarginRule['set'] = {}
    const m = style.getPropertyValue('margin')
    if (m) {
      const t = splitTopLevelSpace(m)
      const vals = t.length === 1 ? [t[0], t[0], t[0], t[0]]
        : t.length === 2 ? [t[0], t[1], t[0], t[1]]
        : t.length === 3 ? [t[0], t[1], t[2], t[1]]
        : t.length === 4 ? [t[0], t[1], t[2], t[3]] : []
      if (vals.length === 4) {
        set.mt = vals[0] === 'auto'; set.mr = vals[1] === 'auto'; set.mb = vals[2] === 'auto'; set.ml = vals[3] === 'auto'
      }
    }
    const sides: [string, 'ml' | 'mr' | 'mt' | 'mb'][] = [['margin-left', 'ml'], ['margin-right', 'mr'], ['margin-top', 'mt'], ['margin-bottom', 'mb']]
    for (const [prop, key] of sides) {
      const v = style.getPropertyValue(prop)
      if (v) set[key] = v.trim() === 'auto'
    }
    if (Object.keys(set).length) rules.push({ sel, set })
  }
  for (const sheet of Array.from(doc.styleSheets)) {
    try {
      const walk = (list: CSSRuleList) => {
        for (const r of Array.from(list)) {
          const sr = r as CSSStyleRule
          if (sr.selectorText && sr.style) {
            // Skip selectors that cannot match normally without pseudo state where
            // base margin differs (pseudo state margins rarely set auto; include all safely).
            pushStyle(sr.selectorText, sr.style)
          }
          if ((r as CSSMediaRule).conditionText && typeof (r as CSSMediaRule).cssRules !== 'undefined') {
            try {
              if (window.matchMedia((r as CSSMediaRule).conditionText).matches) walk((r as CSSMediaRule).cssRules)
            } catch { /* ignore unsupported media query */ }
          } else if ((r as CSSGroupingRule).cssRules) {
            walk((r as CSSGroupingRule).cssRules)
          }
        }
      }
      walk(sheet.cssRules)
    } catch { /* ignore cross-origin sheets */ }
  }
  return rules
}

function resolveAutoFlags(el: StyleElement, rules: AutoMarginRule[]): AutoFlags {
  const flags: AutoFlags = { ml: false, mr: false, mt: false, mb: false }
  for (const rule of rules) {
    try {
      if (el.matches(rule.sel)) {
        const s = rule.set
        if (s.ml !== undefined) flags.ml = s.ml
        if (s.mr !== undefined) flags.mr = s.mr
        if (s.mt !== undefined) flags.mt = s.mt
        if (s.mb !== undefined) flags.mb = s.mb
      }
    } catch { /* selector unsupported in old engine */ }
  }
  // Explicit inline non-polyfill margins win over stylesheet rules.
  const inline: [string, 'ml' | 'mr' | 'mt' | 'mb'][] = [[el.style.marginLeft, 'ml'], [el.style.marginRight, 'mr'], [el.style.marginTop, 'mt'], [el.style.marginBottom, 'mb']]
  for (const [v, k] of inline) {
    if (v) flags[k] = v.trim() === 'auto'
  }
  return flags
}

export function installFlexGapPolyfill(doc: Document = document): boolean {
  if (supportsFlexGap(doc) || doc.documentElement.dataset.flexGapBound === '1') return false
  doc.documentElement.dataset.flexGapBound = '1'

  let selectors: string[] = []
  let autoRules: AutoMarginRule[] = []
  const refreshSelectors = () => {
    selectors = collectFlexSelectors(doc)
    autoRules = collectAutoMarginRules(doc)
  }
  refreshSelectors()

  const originals = new Map<StyleElement, OriginalInlineMargins>()
  const tracked = new Set<StyleElement>()
  const SYNC_ATTR = 'data-navi-gap-sync'
  // Suppress CSS `transition: all` on margin while resetting, measuring and
  // re-applying gutters. Otherwise a 150ms margin transition leaves rects
  // mid-animation during measurement and mis-groups wrapped flex lines.
  if (!doc.querySelector('style[data-navi-gap-style]')) {
    const st = doc.createElement('style')
    st.setAttribute('data-navi-gap-style', '1')
    st.textContent = `[${SYNC_ATTR}] { transition: none !important; }`
    ;(doc.head || doc.documentElement).appendChild(st)
  }

  const apply = () => {
    if (!doc.body) return
    const candidates = new Set<StyleElement>()
    for (const sel of selectors) {
      try {
        doc.querySelectorAll(sel).forEach((node) => {
          const el = asStyleElement(node)
          if (el) candidates.add(el)
        })
      } catch { /* skip selector unsupported in old engine */ }
    }
    doc.querySelectorAll('[style*="flex"]').forEach((node) => {
      const el = asStyleElement(node)
      if (el) candidates.add(el)
    })
    tracked.forEach((el) => candidates.add(el))

    // Pass A: mark managed items to disable transitions synchronously, then
    // restore original inline margins in one batch (never overwrite stylesheet
    // `margin: auto` with a permanent `'0px'`).
    const syncMarked: StyleElement[] = []
    const markSync = (item: StyleElement) => {
      if (!item.hasAttribute(SYNC_ATTR)) {
        item.setAttribute(SYNC_ATTR, '1')
        syncMarked.push(item)
      }
    }
    originals.forEach((_, el) => markSync(el))
    for (const el of candidates) {
      const cs = getComputedStyle(el)
      if (cs.display !== 'flex' && cs.display !== 'inline-flex') continue
      if ((parseFloat(cs.rowGap) || 0) === 0 && (parseFloat(cs.columnGap) || 0) === 0) continue
      for (const child of Array.from(el.children)) {
        const c = asStyleElement(child)
        if (c) markSync(c)
      }
    }
    originals.forEach((m, el) => writeInlineMargins(el, m))

    // Pass B/C: margin-based gutters change outer main sizes and can push a
    // trailing item onto the next wrapped line. Iterate "measure current rects
    // -> recompute line membership -> write margins from cached base margins"
    // until the inline margin signature stabilizes (up to 4 iterations).
    type BaseMargins = { ml: number; mt: number; mr: number; mb: number }
    type ContainerPlan = { items: (StyleElement | null)[]; base: BaseMargins[]; deltas: GapDelta[] }
    const baseCache = new Map<StyleElement, BaseMargins>()
    const NO_AUTO: AutoFlags = { ml: false, mr: false, mt: false, mb: false }
    const writeSide = (item: StyleElement, prop: string, computedBase: number, delta: number, origInline: string) => {
      if (delta) writeProp(item, prop, `${round2(computedBase + delta)}px`)
      else writeProp(item, prop, origInline)
    }
    const candsArr = Array.from(candidates)
    let lastSig: string | null = null
    let lastNextTracked = new Set<StyleElement>()
    for (let iter = 0; iter < 4; iter++) {
      const plans: ContainerPlan[] = []
      for (const el of candsArr) {
        const cs = getComputedStyle(el)
        if (cs.display !== 'flex' && cs.display !== 'inline-flex') continue
        const rowGap = parseFloat(cs.rowGap) || 0
        const colGap = parseFloat(cs.columnGap) || 0
        if (rowGap === 0 && colGap === 0) continue
        const visible: (StyleElement | null)[] = []
        const boxes: GapBox[] = []
        const base: BaseMargins[] = []
        const flags: AutoFlags[] = []
        const canLead: boolean[] = []
        for (const child of Array.from(el.childNodes)) {
          if (child.nodeType === 3) {
            if (!child.nodeValue || !child.nodeValue.trim()) continue
            const range = doc.createRange()
            range.selectNodeContents(child)
            const r = range.getBoundingClientRect()
            range.detach()
            if (r.width <= 0 && r.height <= 0) continue
            visible.push(null)
            boxes.push({ left: r.left, top: r.top, right: r.right, bottom: r.bottom })
            base.push({ ml: 0, mt: 0, mr: 0, mb: 0 })
            flags.push(NO_AUTO)
            canLead.push(false)
            continue
          }
          if (child.nodeType !== 1) continue
          const c = asStyleElement(child as Element)
          if (!c) continue
          const ccs = getComputedStyle(c)
          if (ccs.display === 'none' || ccs.position === 'absolute' || ccs.position === 'fixed') continue
          const r = c.getBoundingClientRect()
          let b = baseCache.get(c)
          if (!b) {
            if (!originals.has(c)) originals.set(c, readInlineMargins(c))
            b = { ml: parseFloat(ccs.marginLeft) || 0, mt: parseFloat(ccs.marginTop) || 0, mr: parseFloat(ccs.marginRight) || 0, mb: parseFloat(ccs.marginBottom) || 0 }
            baseCache.set(c, b)
          }
          visible.push(c)
          boxes.push({ left: r.left, top: r.top, right: r.right, bottom: r.bottom })
          base.push(b)
          flags.push(resolveAutoFlags(c, autoRules))
          canLead.push(true)
        }
        if (!visible.length) continue
        const deltas = computeGapDeltas(boxes, rowGap, colGap, cs.flexDirection, cs.flexWrap, flags, canLead)
        plans.push({ items: visible, base, deltas })
      }

      const nextTracked = new Set<StyleElement>()
      for (const plan of plans) {
        for (let i = 0; i < plan.items.length; i++) {
          const item = plan.items[i]
          if (!item) continue
          const d = plan.deltas[i]
          const b = plan.base[i]
          const orig = originals.get(item) || readInlineMargins(item)
          writeSide(item, 'margin-left', b.ml, d.marginLeft, orig.left)
          writeSide(item, 'margin-top', b.mt, d.marginTop, orig.top)
          writeSide(item, 'margin-right', b.mr, d.marginRight, orig.right)
          writeSide(item, 'margin-bottom', b.mb, d.marginBottom, orig.bottom)
          nextTracked.add(item)
        }
      }
      lastNextTracked = nextTracked
      const sig = Array.from(nextTracked).map((el) => `${el.style.marginLeft}|${el.style.marginTop}|${el.style.marginRight}|${el.style.marginBottom}`).join(';')
      if (lastSig !== null && sig === lastSig) break
      lastSig = sig
    }
    tracked.forEach((el) => {
      if (!lastNextTracked.has(el)) {
        const orig = originals.get(el)
        if (orig) writeInlineMargins(el, orig)
      }
    })
    tracked.clear()
    lastNextTracked.forEach((el) => tracked.add(el))
    // Commit final margins synchronously while transitions are still disabled;
    // removing the markers afterwards then triggers no transition on margins.
    void doc.body.offsetHeight
    for (const item of syncMarked) item.removeAttribute(SYNC_ATTR)
  }

  let scheduled = false
  const schedule = () => {
    if (scheduled) return
    scheduled = true
    const raf = typeof requestAnimationFrame === 'function' ? requestAnimationFrame : (cb: FrameRequestCallback) => setTimeout(() => cb(Date.now()), 16)
    raf(() => { scheduled = false; apply() })
  }

  doc.addEventListener('DOMContentLoaded', () => { refreshSelectors(); schedule() }, { once: true })
  window.addEventListener('resize', schedule, { passive: true })
  window.addEventListener('load', schedule)
  if (typeof MutationObserver === 'function') {
    const mo = new MutationObserver(schedule)
    mo.observe(doc.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ['class'] })
  }
  schedule()
  return true
}
