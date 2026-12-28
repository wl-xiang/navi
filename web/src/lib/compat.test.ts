import { describe, expect, it, beforeEach, vi } from 'vitest'
import {
  convertCssForChrome84,
  formatOklchRgba,
  oklchToRgbValues as buildOklchToRgbValues,
  parseStaticOklch,
  replaceOklchFunctions,
} from '../../scripts/convert-oklch.mjs'
import { letterIconStyle, oklchToCss, oklchToRgbValues } from './color'
import { computeGapDeltas, type GapBox } from './flex-gap'
import { installLegacyFocusVisible, needsLegacyFocusVisible } from './focus'
import { computeRangeProgress } from './range-progress'
import { accentOptions } from '../types'
import { readFileSync } from 'node:fs'

const indexCssRaw = readFileSync('src/styles/index.css', 'utf8')
const workspaceCssRaw = readFileSync('src/styles/workspace.css', 'utf8')

describe('oklch to sRGB conversion', () => {
  it('normalizes percentage lightness and percentage alpha (alpha must not clamp to 1)', () => {
    expect(parseStaticOklch('oklch(54% .235 258)')).toEqual({ r: 0, g: 98, b: 243, alpha: 1 })
    const translucent = parseStaticOklch('oklch(60% .03 262/.25)')
    expect(translucent).toMatchObject({ alpha: 0.25 })
    expect(formatOklchRgba(translucent!)).toBe('rgba(119, 129, 147, 0.25)')
    expect(replaceOklchFunctions('0 10px 30px oklch(.1 .02 270/8%)')).toBe('0 10px 30px rgba(2, 3, 9, 0.08)')
  })

  it('keeps TS runtime and build-time conversion identical', () => {
    const cases: [number, number, number, number?][] = [
      [0.46, 0.235 * 0.55, 210], [0.42, 0.17 * 0.6, 32], [0.54, 0.235, 258, 0.15], [0.99, 0, 0],
    ]
    for (const [l, c, h, a] of cases) {
      expect(oklchToRgbValues(l, c, h, a)).toEqual(buildOklchToRgbValues(l, c, h, a))
      expect(oklchToCss(l, c, h, a)).toBe(formatOklchRgba(buildOklchToRgbValues(l, c, h, a)))
    }
  })

  it('computes letter icon light/dark backgrounds for every accent without oklch()', () => {
    expect(accentOptions).toHaveLength(12)
    for (const { value: accent } of accentOptions) {
      const s = letterIconStyle(190, accent) as Record<string, string | number>
      expect(s['--letter-hue']).toBe('190')
      expect(String(s['--letter-bg'])).toMatch(/^rgb\(\d+, \d+, \d+\)$/)
      expect(String(s['--letter-bg-dark'])).toMatch(/^rgb\(\d+, \d+, \d+\)$/)
    }
  })

  it('converts every accent palette in raw CSS to sRGB with matching --primary-rgb and dot colors', () => {
    const out = convertCssForChrome84(indexCssRaw + '\n' + workspaceCssRaw)
    expect(out).not.toContain('oklch(')
    for (const { value } of accentOptions) {
      const sel = value === 'blue' ? ':root' : `:root[data-accent="${value}"]`
      const rootRule = out.split('}').find(rule => rule.includes(sel) && rule.includes('--primary:'))
      expect(rootRule, `missing light rule for ${value}`).toBeTruthy()
      const m = rootRule!.match(/--primary:\s*(rgb\([^)]+\));[^}]*--primary-rgb:\s*([^;]+);/)
      expect(m, `missing --primary-rgb for ${value}`).toBeTruthy()
      const expectedTriplet = m![1].slice(4, -1)
      expect(m![2].replace(/\s+/g, '')).toBe(expectedTriplet.replace(/\s+/g, ''))
      const darkSel = value === 'blue' ? '.dark' : `.dark[data-accent="${value}"]`
      const darkRule = out.split('}').find(rule => rule.includes(darkSel) && rule.includes('--primary:'))
      expect(darkRule, `missing dark rule for ${value}`).toBeTruthy()
      expect(darkRule!).toContain('--primary-rgb:')
      const dotRule = out.split('}').find(rule => rule.includes(`.accent-dot[data-color="${value}"]`))
      expect(dotRule, `missing dot color for ${value}`).toMatch(/--dot:\s*rgb\(\d+,\s*\d+,\s*\d+\)/)
    }
  })
})

const normalizeRuleSpaces = (css: string) => css.replace(/\s+/g, ' ').replace(/\s*([{};:])\s*/g, '$1')

describe('convertCssForChrome84', () => {
  it('unwraps @layer, expands inset, converts oklch and rejects leftover relative oklch', () => {
    const out = convertCssForChrome84('@layer theme, base; @layer base { .card { inset: 4px 8px; background: oklch(1 0 0/.75); } }')
    expect(out).not.toContain('@layer')
    expect(out).not.toContain('oklch(')
    expect(out).not.toContain('inset:')
    const norm = normalizeRuleSpaces(out)
    expect(norm).toContain('top:4px')
    expect(norm).toContain('right:8px')
    expect(norm).toContain('bottom:4px')
    expect(norm).toContain('left:8px')
    expect(out).toMatch(/background:\s*rgba\(255,\s*255,\s*255,\s*0\.75\)/)
  })

  it('derives --primary-rgb and converts primary alpha-only relative colors', () => {
    const out = convertCssForChrome84(':root { --primary: oklch(54% .235 258); } .card:hover { border-color: oklch(from var(--primary) l c h/55%); box-shadow: 0 0 0 3px oklch(from var(--primary) l c h/15%); }')
    expect(normalizeRuleSpaces(out)).toContain('--primary-rgb:0, 98, 243')
    expect(out).toMatch(/rgba\(var\(--primary-rgb\),\s*0\.55\)/)
    expect(out).toMatch(/rgba\(var\(--primary-rgb\),\s*0\.15\)/)
    expect(() => convertCssForChrome84('.x { color: oklch(from red calc(l * .5) c h); }')).toThrow(/Unsupported relative oklch/)
  })

  it('splits mixed legacy/modern selector lists so Chrome 84 keeps legacy rules', () => {
    const out = convertCssForChrome84('button, input:where([type="button"]), :-moz-focusring { border: 0 solid; }')
    const norm = normalizeRuleSpaces(out)
    expect(norm).toContain('button{border:0 solid;')
    expect(norm).toContain('input:where([type="button"]){border:0 solid;')
    expect(norm).not.toMatch(/button\{[^}]*:where\(/)
  })

  it('emits class-based focus-visible mirror rules right after the original rule', () => {
    const out = convertCssForChrome84(':focus-visible { outline: 2px solid var(--primary); } .dropdown-trigger:focus-visible { border-color: var(--primary); }')
    const norm = normalizeRuleSpaces(out)
    expect(norm).toContain(':focus-visible{outline:2px solid var(--primary);}')
    expect(norm).toContain('.navi-focus-visible{outline:2px solid var(--primary);}')
    expect(norm).toContain('.dropdown-trigger.navi-focus-visible{border-color:var(--primary);}')
  })

  it('leaves keyframes selectors untouched', () => {
    const out = convertCssForChrome84('@keyframes spin { from { transform: rotate(0deg) } to { transform: rotate(360deg) } }')
    expect(out).toMatch(/from\s*\{\s*transform:\s*rotate\(0deg\)\s*\}/)
  })
})

describe('flex gap geometry emulation', () => {
  it('spaces nowrap row items by columnGap without shifting the first item', () => {
    const boxes: GapBox[] = [{ left: 0, top: 0, right: 40, bottom: 20 }, { left: 40, top: 0, right: 80, bottom: 20 }, { left: 80, top: 0, right: 120, bottom: 20 }]
    const d = computeGapDeltas(boxes, 10, 10, 'row', 'nowrap')
    expect(d[0]).toEqual({ marginLeft: 0, marginTop: 0, marginRight: 0, marginBottom: 0 })
    expect(d[1].marginLeft).toBe(10)
    expect(d[2].marginLeft).toBe(10)
  })

  it('spaces wrapped rows by rowGap and starts each wrapped row without leading margin', () => {
    const boxes: GapBox[] = [
      { left: 0, top: 0, right: 40, bottom: 20 }, { left: 40, top: 0, right: 80, bottom: 20 },
      { left: 0, top: 20, right: 40, bottom: 40 }, { left: 40, top: 20, right: 80, bottom: 40 },
    ]
    const d = computeGapDeltas(boxes, 8, 10, 'row', 'wrap')
    expect(d[2].marginTop).toBe(8)
    expect(d[3].marginTop).toBe(8)
    expect(d[2].marginLeft).toBe(0) // first item on wrapped row gets no extra left margin
    expect(d[3].marginLeft).toBe(10)
  })

  it('handles column direction main-axis gaps', () => {
    const boxes: GapBox[] = [{ left: 0, top: 0, right: 50, bottom: 20 }, { left: 0, top: 20, right: 50, bottom: 40 }]
    const d = computeGapDeltas(boxes, 6, 12, 'column', 'nowrap')
    expect(d[1].marginTop).toBe(6)
  })

  it('uses pure additive margins even when base flex items overlap or overflow', () => {
    // Simulates a 270px card-actions row with 7 non-shrinking 40px buttons where
    // flex:1 spacer computes negative/overlapping positions in base layout.
    const boxes: GapBox[] = [
      { left: 0, top: 0, right: 40, bottom: 40 },
      { left: 40, top: 0, right: 80, bottom: 40 },
      { left: 20, top: 0, right: 20, bottom: 40 }, // collapsed/overlapping spacer
    ]
    const d = computeGapDeltas(boxes, 2, 2, 'row', 'nowrap')
    expect(d[1].marginLeft).toBe(2)
    expect(d[2].marginLeft).toBe(2)
    expect(d[0].marginRight).toBe(0)
  })

  it('routes gutter to previous element margin-right for anonymous text flex items', () => {
    const boxes: GapBox[] = [{ left: 0, top: 0, right: 19, bottom: 19 }, { left: 19, top: 0, right: 91, bottom: 19 }]
    const d = computeGapDeltas(boxes, 8, 8, 'row', 'nowrap', undefined, [true, false])
    expect(d[0].marginRight).toBe(8)
    expect(d[1].marginLeft).toBe(0)
  })

  it('preserves margin-left:auto on items and puts extra gutter on previous margin-right', () => {
    const boxes: GapBox[] = [{ left: 0, top: 0, right: 153, bottom: 40 }, { left: 184, top: 0, right: 704, bottom: 40 }, { left: 705, top: 0, right: 1158, bottom: 40 }]
    const noAuto = { ml: false, mr: false, mt: false, mb: false }
    const d = computeGapDeltas(boxes, 16, 16, 'row', 'nowrap', [noAuto, { ...noAuto, ml: true }, noAuto])
    expect(d[0].marginRight).toBe(16) // brand gets extra right margin for auto-left search
    expect(d[1].marginLeft).toBe(0) // search keeps margin-left: auto untouched
    expect(d[1].marginRight).toBe(0)
    expect(d[2].marginLeft).toBe(16) // non-auto actions get additive left gap
  })
})

describe('focus-visible compatibility', () => {
  beforeEach(() => {
    document.documentElement.removeAttribute('data-legacy-focus-bound')
    document.body.innerHTML = '<button id="b">btn</button>'
  })

  it('is inactive when selector(:focus-visible) is supported', () => {
    vi.stubGlobal('CSS', { supports: () => true })
    try {
      expect(needsLegacyFocusVisible()).toBe(false)
      expect(installLegacyFocusVisible(document)).toBe(false)
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('adds and removes class on keyboard focus vs pointer focus when unsupported', () => {
    vi.stubGlobal('CSS', { supports: () => false })
    try {
      expect(installLegacyFocusVisible(document)).toBe(true)
      const btn = document.getElementById('b') as HTMLButtonElement
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
      btn.focus()
      expect(btn.classList.contains('navi-focus-visible')).toBe(true)
      document.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      expect(btn.classList.contains('navi-focus-visible')).toBe(false)
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('matches programmatic button-triggered autofocus heuristics on text inputs', () => {
    document.body.innerHTML = '<button id="b">open</button><input id="t" type="text">'
    document.documentElement.removeAttribute('data-legacy-focus-bound')
    vi.stubGlobal('CSS', { supports: () => false })
    try {
      expect(installLegacyFocusVisible(document)).toBe(true)
      const btn = document.getElementById('b') as HTMLButtonElement
      const input = document.getElementById('t') as HTMLInputElement
      // Mouse click on modal-open button -> programmatic focus into input: no focus-visible.
      btn.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      input.focus()
      expect(input.classList.contains('navi-focus-visible')).toBe(false)
      // Direct pointer press on the text input then release: matches :focus-visible.
      input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      input.focus()
      input.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }))
      expect(input.classList.contains('navi-focus-visible')).toBe(true)
    } finally {
      vi.unstubAllGlobals()
    }
  })
})

describe('range accent-color fallback', () => {
  it('computes clamped percentage progress with min/max bounds', () => {
    expect(computeRangeProgress(20, 0, 60)).toBe(33.33)
    expect(computeRangeProgress(20, 20, 60)).toBe(0)
    expect(computeRangeProgress(60, 20, 40)).toBe(100)
    expect(computeRangeProgress(10, 10, 10)).toBe(0)
  })
})
