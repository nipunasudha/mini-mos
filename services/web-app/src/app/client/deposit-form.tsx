'use client'

import { type FormEvent, useRef, useState, useTransition } from 'react'
import { type Attempt, attemptFor } from '@/lib/attempt'
import { parseCents } from '@/lib/money'
import type { Result } from '@/lib/types'
import { deposit } from './actions'

export function DepositForm() {
  const unfinished = useRef<Attempt | null>(null)
  const [result, setResult] = useState<Result>(null)
  const [pending, startTransition] = useTransition()

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const cents = parseCents(String(new FormData(form).get('amount')))
    if (cents === null) {
      setResult({ ok: false, message: 'Enter an amount from $0.01 to $100,000, such as 2500 or 2500.50.' })
      return
    }
    const attempt = attemptFor(unfinished.current, cents, () => crypto.randomUUID())
    unfinished.current = attempt
    startTransition(async () => {
      let next: Result
      try {
        next = await deposit(attempt.key, attempt.cents)
      } catch {
        next = {
          ok: false,
          message: 'The app did not answer. Try again: the same deposit is never added twice.',
        }
      }
      if (next?.ok) unfinished.current = null
      setResult(next)
    })
  }

  return (
    <section>
      <h2>Deposit your pay</h2>
      <form onSubmit={submit} className="row">
        <label className="field">
          Amount in dollars
          <input name="amount" inputMode="decimal" autoComplete="off" defaultValue="2500.00" required />
        </label>
        <button type="submit" disabled={pending}>
          {pending ? 'Depositing' : result && !result.ok ? 'Try again' : 'Deposit'}
        </button>
      </form>
      <p role="status" className={result?.ok ? 'good' : 'bad'}>
        {result?.message}
      </p>
    </section>
  )
}
