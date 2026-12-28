import postcss from 'postcss'

const postcssLib = postcss.default || postcss

export function extractFunctions(text, name) {
  const out = []
  let idx = 0
  while (true) {
    const start = text.indexOf(name + '(', idx)
    if (start < 0) break
    let depth = 0
    let i = start + name.length
    for (; i < text.length; i++) {
      if (text[i] === '(') depth++
      else if (text[i] === ')') {
        depth--
        if (depth === 0) { i++; break }
      }
    }
    if (depth !== 0) throw new Error(`Unbalanced ${name}() in CSS`)
    out.push(text.slice(start, i))
    idx = i
  }
  return out
}

export function oklchToRgbValues(l, c, h, alpha = 1) {
  const hr = (h * Math.PI) / 180
  const a = c * Math.cos(hr)
  const b = c * Math.sin(hr)
  const l_ = l + 0.3963377774 * a + 0.2158037573 * b
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b
  const s_ = l - 0.0894841775 * a - 1.2914855480 * b
  const l3 = l_ * l_ * l_
  const m3 = m_ * m_ * m_
  const s3 = s_ * s_ * s_
  const toSrgb = (x) => (x <= 0.0031308 ? 12.92 * x : 1.055 * Math.pow(x, 1 / 2.4) - 0.055)
  const toByte = (v) => Math.max(0, Math.min(255, Math.round(v * 255)))
  return {
    r: toByte(toSrgb(+4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3)),
    g: toByte(toSrgb(-1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3)),
    b: toByte(toSrgb(-0.0041960863 * l3 - 0.7034186147 * m3 + 1.7076147010 * s3)),
    alpha: Math.max(0, Math.min(1, alpha)),
  }
}

export function formatAlpha(alpha) {
  return String(Number(alpha.toFixed(4)))
}

export function formatOklchRgba(v) {
  return v.alpha >= 1
    ? `rgb(${v.r}, ${v.g}, ${v.b})`
    : `rgba(${v.r}, ${v.g}, ${v.b}, ${formatAlpha(v.alpha)})`
}

export function parseStaticOklch(fn) {
  const inner = fn.slice(fn.indexOf('(') + 1, fn.lastIndexOf(')')).trim()
  if (inner.startsWith('from ')) return null
  const m = inner.match(/^(-?[\d.]+)(%?)\s+(-?[\d.]+)\s+(-?[\d.]+)(?:\s*\/\s*(-?[\d.]+)(%?))?$/)
  if (!m) throw new Error(`Unrecognized oklch syntax: ${fn}`)
  const l = m[2] === '%' ? parseFloat(m[1]) / 100 : parseFloat(m[1])
  const alpha = m[5] === undefined ? 1 : (m[6] === '%' ? parseFloat(m[5]) / 100 : parseFloat(m[5]))
  return oklchToRgbValues(l, parseFloat(m[3]), parseFloat(m[4]), alpha)
}

export function replaceOklchFunctions(value) {
  let result = value
  for (const fn of extractFunctions(value, 'oklch')) {
    const staticColor = parseStaticOklch(fn)
    let replacement
    if (staticColor) {
      replacement = formatOklchRgba(staticColor)
    } else {
      const inner = fn.slice(fn.indexOf('(') + 1, fn.lastIndexOf(')')).trim()
      const rel = inner.match(/^from\s+var\(--primary\)\s+l\s+c\s+h\s*\/\s*([\d.]+)(%?)$/)
      if (!rel) throw new Error(`Unsupported relative oklch (handle explicitly in CSS/TS): ${fn}`)
      const alpha = rel[2] === '%' ? parseFloat(rel[1]) / 100 : parseFloat(rel[1])
      replacement = alpha >= 1 ? 'var(--primary)' : `rgba(var(--primary-rgb), ${formatAlpha(alpha)})`
    }
    result = result.replace(fn, replacement)
  }
  return result
}

function expandInsetDecl(decl) {
  const parts = postcssLib.list.space(decl.value)
  if (parts.length < 1 || parts.length > 4) return [decl]
  const [top, right = top, bottom = top, left = right] = parts
  return [
    decl.clone({ prop: 'top', value: top }),
    decl.clone({ prop: 'right', value: right }),
    decl.clone({ prop: 'bottom', value: bottom }),
    decl.clone({ prop: 'left', value: left }),
  ]
}

function isKeyframeRule(rule) {
  let p = rule.parent
  while (p) {
    if (p.type === 'atrule' && /keyframes$/i.test(p.name)) return true
    p = p.parent
  }
  return false
}

const LEGACY_SELECTOR_UNSUPPORTED = /:where\(|:is\(|:has\(|:-moz-|:focus-visible\b/

export function convertCssForChrome84(cssText) {
  const root = postcssLib.parse(cssText)

  // 1. Flatten cascade layers so Chrome <99 does not ignore entire @layer blocks.
  for (let guard = 0; guard < 10000; guard++) {
    let layer = null
    root.walkAtRules('layer', (node) => { if (!layer) layer = node })
    if (!layer) break
    if (layer.nodes) layer.replaceWith(...layer.nodes)
    else layer.remove()
  }

  // 2. Convert colors, derive --primary-rgb triplets, and expand inset shorthands.
  const insetDecls = []
  root.walkDecls((decl) => {
    if (decl.prop === '--primary' && decl.value.includes('oklch(') && !decl.value.includes('from ')) {
      const parsed = parseStaticOklch(extractFunctions(decl.value, 'oklch')[0])
      decl.parent.insertAfter(decl, postcssLib.decl({ prop: '--primary-rgb', value: `${parsed.r}, ${parsed.g}, ${parsed.b}`, important: decl.important }))
    }
    if (decl.value.includes('oklch(')) decl.value = replaceOklchFunctions(decl.value)
    if (decl.prop === 'inset') insetDecls.push(decl)
  })
  for (const decl of insetDecls) decl.replaceWith(...expandInsetDecl(decl))

  // 3. Split mixed selector lists: Chrome 84 drops the whole rule if one branch has
  //    an unknown pseudo-class (:where/:is), which would otherwise kill valid selectors.
  //    Rules with only modern selectors stay untouched so Chrome 84 simply ignores them
  //    and modern Chrome keeps the exact original specificity and cascade order.
  const rules = []
  root.walkRules((rule) => { if (!isKeyframeRule(rule)) rules.push(rule) })
  for (const rule of rules) {
    const selectors = rule.selectors
    const legacy = selectors.filter((s) => !LEGACY_SELECTOR_UNSUPPORTED.test(s))
    const modern = selectors.filter((s) => LEGACY_SELECTOR_UNSUPPORTED.test(s))
    if (modern.length && legacy.length) {
      const clones = [
        rule.clone({ selectors: legacy }),
        ...modern.map((sel) => rule.clone({ selector: sel })),
      ]
      rule.replaceWith(...clones)
    }
  }

  // 4. Mirror :focus-visible rules with a class-driven fallback used by the
  //    lightweight polyfill on browsers lacking :focus-visible (Chrome <86).
  //    Modern Chrome never receives the class, so these rules are inert there.
  const focusRules = []
  root.walkRules((rule) => {
    if (!isKeyframeRule(rule) && rule.selector && rule.selector.includes(':focus-visible')) focusRules.push(rule)
  })
  for (const rule of focusRules) {
    rule.after(rule.clone({ selectors: rule.selectors.map((s) => s.replace(/:focus-visible\b/g, '.navi-focus-visible')) }))
  }

  const output = root.toString()
  if (output.includes('oklch(') || output.includes('@layer')) {
    throw new Error('Chrome 84 CSS conversion left unsupported oklch() or @layer in output')
  }
  return output
}

export function chrome84CssPlugin() {
  return {
    name: 'navi-chrome84-css',
    apply: 'build',
    enforce: 'post',
    generateBundle(_, bundle) {
      for (const item of Object.values(bundle)) {
        if (item.type === 'asset' && item.fileName.endsWith('.css')) {
          item.source = convertCssForChrome84(String(item.source))
        }
      }
    },
  }
}
