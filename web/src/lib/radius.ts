export function normalizeRadius(value: number) {
  return Number.isFinite(value) ? Math.max(8, Math.min(24, Math.round(value))) : 20
}

export function nestedRadius(R: number, B: number, d: number, shortSide = Number.POSITIVE_INFINITY) {
  let radius: number
  if (d <= 0.5 * R) radius = R - d
  else if (d <= 1.25 * R) radius = 0.5 * R
  else if (d < 2 * R) radius = 0.5 * R + (B - 0.5 * R) * ((d - 1.25 * R) / (0.75 * R))
  else radius = B
  return Math.max(0, Math.min(radius, shortSide / 2))
}
