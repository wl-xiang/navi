import { describe, expect, it } from 'vitest'
import { cardActionsLayout, countChipWidth } from './card-actions-layout'

describe('card action layout', () => {
  it('keeps full visit text on wide cards with all actions', () => {
    expect(cardActionsLayout(598, 98765)).toEqual({ density: 'roomy', countMode: 'full', buttons: 'all' })
    expect(cardActionsLayout(394, 98765)).toEqual({ density: 'standard', countMode: 'full', buttons: 'all' })
    expect(cardActionsLayout(370, 98765)).toEqual({ density: 'balanced', countMode: 'full', buttons: 'all' })
  })

  it('switches to a numeric bubble on compact cards or when full text cannot fit', () => {
    expect(cardActionsLayout(344, 98765)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'all' })
    expect(cardActionsLayout(305, 98765)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'all' })
    expect(cardActionsLayout(293, 98765)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'all' })
    expect(cardActionsLayout(275, 98765)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'all' })
    // 较宽档位遇超长次数时退回气泡，避免完整文字溢出。
    expect(cardActionsLayout(345, 123456789)).toEqual({ density: 'balanced', countMode: 'bubble', buttons: 'all' })
  })

  it('collapses secondary buttons into the more menu only when even the bubble does not fit', () => {
    expect(cardActionsLayout(257, 98765)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'essential' })
    expect(cardActionsLayout(191, 12345)).toEqual({ density: 'compact', countMode: 'bubble', buttons: 'essential' })
  })

  it('handles cards without visits and keeps wider cards on the roomiest density', () => {
    expect(cardActionsLayout(293, 0)).toEqual({ density: 'compact', countMode: 'full', buttons: 'all' })
    expect(cardActionsLayout(191, 0)).toEqual({ density: 'compact', countMode: 'full', buttons: 'essential' })
    expect(cardActionsLayout(482, 0)).toEqual({ density: 'roomy', countMode: 'full', buttons: 'all' })
  })

  it('grows the chip width with digit count and keeps bubble narrower than full text', () => {
    for (const count of [1, 42, 98765, 123456789]) {
      expect(countChipWidth(count, 'bubble')).toBeLessThan(countChipWidth(count, 'full'))
    }
    expect(countChipWidth(98765, 'full')).toBeGreaterThan(countChipWidth(42, 'full'))
  })
})