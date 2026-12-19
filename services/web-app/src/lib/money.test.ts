import { describe, expect, it } from 'vitest'
import { dollars, parseCents } from './money'

describe('parseCents', () => {
  it.each([
    ['2500', 250000],
    ['2500.5', 250050],
    ['2500.50', 250050],
    ['0.01', 1],
    ['1.10', 110],
    ['19.99', 1999], // 19.99 * 100 is 1998.9999999999998
    [' 2,500.00 ', 250000],
    ['$45', 4500],
    ['100000', 10000000],
  ])('reads %j', (text, cents) => {
    expect(parseCents(text)).toBe(cents)
  })

  it.each(['', '0', '0.00', '-5', '1.234', '1e5', '100000.01', '.', '5.', 'abc', '1 000', '1,00', 'NaN'])(
    'refuses %j',
    (text) => {
      expect(parseCents(text)).toBeNull()
    },
  )
})

it('shows cents as dollars', () => {
  expect(dollars(250050)).toBe('$2,500.50')
  expect(dollars(-4500)).toBe('-$45.00')
  expect(dollars(0)).toBe('$0.00')
})
