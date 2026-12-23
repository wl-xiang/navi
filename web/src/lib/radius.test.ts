import { describe, expect, it } from 'vitest'
import { nestedRadius, normalizeRadius } from './radius'

describe('normalizeRadius', () => {
  it('uses the larger default and clamps the supported range', () => {
    expect(normalizeRadius(16)).toBe(16)
    expect(normalizeRadius(3)).toBe(8)
    expect(normalizeRadius(40)).toBe(24)
    expect(normalizeRadius(18.6)).toBe(19)
    expect(normalizeRadius(Number.NaN)).toBe(20)
  })
})

describe('nestedRadius', () => {
  it('matches the design reference table', () => {
    expect(nestedRadius(12, 8, 13)).toBe(6)
    expect(nestedRadius(16, 6, 17)).toBe(8)
    expect(nestedRadius(16, 8, 25)).toBe(8)
    expect(nestedRadius(12, 8, 5)).toBe(7)
  })
  it('uses independent radius with enough separation and caps at half short side', () => {
    expect(nestedRadius(12, 8, 24)).toBe(8)
    expect(nestedRadius(12, 8, 13, 8)).toBe(4)
  })
  it('matches the derived defaults used by global nested components at radius=16', () => {
    expect(nestedRadius(10, 7.2, 6)).toBe(5) // 输入框内文件选择按钮：R=radius-sm，d=1+5
    expect(nestedRadius(16, 10, 17)).toBe(8) // 提示条内按钮：R=radius，d=1+16
    expect(nestedRadius(10, 10, 7)).toBe(5) // 根分组卡片底部操作按钮：R=卡片 10，d=1+6
    expect(nestedRadius(8, 10, 7)).toBe(4) // 子分组卡片底部操作按钮：R=卡片 8，d=1+6
    expect(nestedRadius(16, 10, 13)).toBe(8) // 子分组头部控件：R=radius，d=1+12
    expect(nestedRadius(20, 10, 17)).toBe(10) // 根分组头部控件与卡片：R=radius-lg，d=1+16
  })
})
