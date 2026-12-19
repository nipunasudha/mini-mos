import { expect, it } from 'vitest'
import { attemptFor } from './attempt'

let n = 0
const newKey = () => `key-${++n}`

it('reuses the key when the same amount is tried again', () => {
  const first = attemptFor(null, 4500, newKey)
  expect(attemptFor(first, 4500, newKey)).toEqual(first)
})

it('makes a new key for a changed amount', () => {
  const first = attemptFor(null, 4500, newKey)
  const second = attemptFor(first, 4600, newKey)
  expect(second.cents).toBe(4600)
  expect(second.key).not.toBe(first.key)
})

it('makes a new key once the last attempt is finished', () => {
  expect(attemptFor(null, 4500, newKey).key).not.toBe(attemptFor(null, 4500, newKey).key)
})
