'use client'

import { useActionState } from 'react'
import { createClient } from './actions'

export function CreateClientForm() {
  const [result, action, pending] = useActionState(createClient, null)
  return (
    <section>
      <h2>Create a client</h2>
      <p className="quiet">
        They start with four empty pots, a plan for splitting their pay, and four bills.
      </p>
      <form action={action} className="row">
        <label className="field">
          Name
          <input name="name" maxLength={60} autoComplete="off" required />
        </label>
        <button type="submit" disabled={pending}>
          Create client
        </button>
      </form>
      <p role="status" className="bad">
        {result?.message}
      </p>
    </section>
  )
}
