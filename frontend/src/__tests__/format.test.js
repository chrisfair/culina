import { describe, expect, it } from 'vitest'
import { addDays, formatIngredient, formatQty, formatTimer, startOfWeekMonday, toISODate } from '../format.js'

describe('format helpers', () => {
  it('formats quantities as clean fractions', () => {
    expect(formatQty(null)).toBe('')
    expect(formatQty(0)).toBe('')
    expect(formatQty(-2)).toBe('')
    expect(formatQty(0.01)).toBe('0')
    expect(formatQty(0.98)).toBe('1')
    expect(formatQty(0.125)).toBe('1/8')
    expect(formatQty(0.25)).toBe('1/4')
    expect(formatQty(0.333)).toBe('1/3')
    expect(formatQty(0.5)).toBe('1/2')
    expect(formatQty(0.667)).toBe('2/3')
    expect(formatQty(0.75)).toBe('3/4')
    expect(formatQty(1.5)).toBe('1 1/2')
    expect(formatQty(1.2)).toBe('1.2')
  })

  it('formats ingredients with scaling and notes', () => {
    expect(formatIngredient({ quantity: 1, unit: 'cup', item: 'flour', note: 'sifted' }, 2)).toBe('2 cup flour, sifted')
    expect(formatIngredient({ quantity: 0.5, unit: '', item: 'onion' }, 1)).toBe('1/2 onion')
    expect(formatIngredient({ raw_text: 'Salt to taste' })).toBe('Salt to taste')
    expect(formatIngredient({ item: 'Pepper' })).toBe('Pepper')
    expect(formatIngredient({})).toBe('')
  })

  it('formats timers', () => {
    expect(formatTimer(-5)).toBe('0:00')
    expect(formatTimer(0)).toBe('0:00')
    expect(formatTimer(65)).toBe('1:05')
    expect(formatTimer(600)).toBe('10:00')
  })

  it('handles date helpers including Sunday start-of-week', () => {
    const sun = new Date(2026, 11, 27) // Sunday Dec 27 2026
    expect(toISODate(startOfWeekMonday(sun))).toBe('2026-12-21')
    const wed = new Date(2026, 11, 23)
    expect(toISODate(startOfWeekMonday(wed))).toBe('2026-12-21')
    expect(toISODate(addDays(wed, 2))).toBe('2026-12-25')
  })
})
