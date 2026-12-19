'use client'

import { useActionState } from 'react'
import { returnNextPayments } from '../../actions'

/** left is null when the bank does not answer. */
export function ReturnsForm({ id, left }: { id: string; left: number | null }) {
  const [result, action, pending] = useActionState(returnNextPayments.bind(null, id), null)
  return (
    <section>
      <h2>Make the bank send payments back</h2>
      <p className="quiet">
        A returned payment puts the money back in its pot. The bill is tried again on the client&rsquo;s next
        deposit.
      </p>
      <form action={action} className="row">
        <label className="field">
          Payments to return
          <select name="count" defaultValue="1">
            {[0, 1, 2, 3, 4, 5].map((n) => (
              <option key={n}>{n}</option>
            ))}
          </select>
        </label>
        <button type="submit" disabled={pending}>
          Set returns
        </button>
      </form>
      <p>
        {left === null
          ? 'bank-emulator is not answering, so the number left is unknown.'
          : `Still to return: ${left}`}
      </p>
      <p role="status" className={result?.ok ? 'good' : 'bad'}>
        {result?.message}
      </p>
    </section>
  )
}
