import { randomBytes } from 'node:crypto'
import { describe, expect, it } from 'vitest'
import { openSession, sealSession } from './session'

const key = randomBytes(32)
const client = { role: 'client', clientId: 'c-1', name: 'Ann' } as const
const admin = { role: 'admin' } as const

describe('session', () => {
  it('gives back what was sealed', () => {
    expect(openSession(sealSession(client, key), 'client', key)).toEqual(client)
    expect(openSession(sealSession(admin, key), 'admin', key)).toEqual(admin)
  })

  it('refuses a client session used as an admin one, and the reverse', () => {
    expect(openSession(sealSession(client, key), 'admin', key)).toBeNull()
    expect(openSession(sealSession(admin, key), 'client', key)).toBeNull()
  })

  it('refuses a changed body that keeps the old signature', () => {
    const [, signature] = sealSession(client, key).split('.')
    for (const forged of [admin, { ...client, clientId: 'c-2' }]) {
      const body = Buffer.from(JSON.stringify(forged)).toString('base64url')
      expect(openSession(`${body}.${signature}`, forged.role, key)).toBeNull()
    }
  })

  it('refuses another key, so a restart signs everyone out', () => {
    expect(openSession(sealSession(admin, randomBytes(32)), 'admin', key)).toBeNull()
  })

  it.each([undefined, '', '.', 'abc', 'a.b.c', `${Buffer.from('not json').toString('base64url')}.x`])(
    'refuses %j',
    (token) => {
      expect(openSession(token, 'client', key)).toBeNull()
    },
  )
})
