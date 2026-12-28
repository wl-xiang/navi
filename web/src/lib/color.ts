import type { CSSProperties } from 'react'
import type { Accent } from '../types'

// sRGB conversion for OKLCH (Björn Ottosson OKLab matrices). Used at runtime only
// for letter icons whose lightness/chroma/hue vary per card; static palette colors
// are converted at build time by web/scripts/convert-oklch.mjs.
export function oklchToRgbValues(l: number, c: number, h: number, alpha = 1) {
  const hr = (h * Math.PI) / 180
  const a = c * Math.cos(hr)
  const b = c * Math.sin(hr)
  const l_ = l + 0.3963377774 * a + 0.2158037573 * b
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b
  const s_ = l - 0.0894841775 * a - 1.2914855480 * b
  const l3 = l_ * l_ * l_
  const m3 = m_ * m_ * m_
  const s3 = s_ * s_ * s_
  const toSrgb = (x: number) => (x <= 0.0031308 ? 12.92 * x : 1.055 * Math.pow(x, 1 / 2.4) - 0.055)
  const toByte = (v: number) => Math.max(0, Math.min(255, Math.round(v * 255)))
  return {
    r: toByte(toSrgb(+4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3)),
    g: toByte(toSrgb(-1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3)),
    b: toByte(toSrgb(-0.0041960863 * l3 - 0.7034186147 * m3 + 1.7076147010 * s3)),
    alpha: Math.max(0, Math.min(1, alpha)),
  }
}

export function oklchToCss(l: number, c: number, h: number, alpha = 1): string {
  const { r, g, b, alpha: a } = oklchToRgbValues(l, c, h, alpha)
  const av = String(Number(a.toFixed(4)))
  return a >= 1 ? `rgb(${r}, ${g}, ${b})` : `rgba(${r}, ${g}, ${b}, ${av})`
}

// Primary chroma per accent (from index.css light and dark --primary definitions).
const PRIMARY_CHROMA_LIGHT: Record<Accent, number> = {
  blue: 0.235, violet: 0.22, green: 0.15, orange: 0.16, rose: 0.2,
  red: 0.223, pink: 0.239, lime: 0.147, teal: 0.102, cyan: 0.11, indigo: 0.288, magenta: 0.251,
}
const PRIMARY_CHROMA_DARK: Record<Accent, number> = {
  blue: 0.18, violet: 0.17, green: 0.15, orange: 0.16, rose: 0.17,
  red: 0.243, pink: 0.273, lime: 0.167, teal: 0.118, cyan: 0.123, indigo: 0.192, magenta: 0.301,
}

export function letterIconStyle(hue: number, accent: Accent): CSSProperties {
  return {
    '--letter-hue': String(hue),
    '--letter-bg': oklchToCss(0.46, PRIMARY_CHROMA_LIGHT[accent] * 0.55, hue),
    '--letter-bg-dark': oklchToCss(0.42, PRIMARY_CHROMA_DARK[accent] * 0.6, hue),
  } as CSSProperties
}
