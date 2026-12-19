'use server'

import { refresh } from 'next/cache'
import { signOut } from '@/lib/auth'
import { depositToMe } from '@/lib/client-api'
import { ApiError, NoAnswerError } from '@/lib/http'
import { dollars } from '@/lib/money'
import type { Result } from '@/lib/types'

export const signOutClient = async () => signOut('client')

/** The browser sends cents and a key; both are checked again by ledger-api. */
export async function deposit(key: string, cents: number): Promise<Result> {
  if (!/^[\w-]{8,64}$/.test(key) || !Number.isSafeInteger(cents) || cents < 1 || cents > 100_000_00) {
    return { ok: false, message: 'Enter an amount from $0.01 to $100,000.' }
  }
  try {
    await depositToMe(key, cents)
  } catch (error) {
    if (error instanceof NoAnswerError) {
      return {
        ok: false,
        message: 'ledger-api did not answer. Try again: the same deposit is never added twice.',
      }
    }
    if (error instanceof ApiError)
      return { ok: false, message: `ledger-api refused the deposit: ${error.message}.` }
    throw error // includes the redirect for a session that has ended
  }
  refresh()
  return { ok: true, message: `${dollars(cents)} deposited and split into your pots.` }
}
