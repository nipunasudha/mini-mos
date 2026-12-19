'use server'

import { refresh } from 'next/cache'
import { redirect } from 'next/navigation'
import * as admin from '@/lib/admin-api'
import { signOut } from '@/lib/auth'
import { ApiError, NoAnswerError } from '@/lib/http'
import type { Result } from '@/lib/types'

export const signOutAdmin = async () => signOut('admin')

export async function createClient(_: Result, form: FormData): Promise<Result> {
  const name = String(form.get('name') ?? '').trim()
  if (name === '' || name.length > 60) return { ok: false, message: 'Enter a name of up to 60 characters.' }
  let id: string
  try {
    id = await admin.createClient(name)
  } catch (error) {
    return explain(error, 'ledger-api')
  }
  redirect(`/admin/clients/${id}`)
}

export async function returnNextPayments(id: string, _: Result, form: FormData): Promise<Result> {
  const count = Number(form.get('count'))
  if (!Number.isInteger(count) || count < 0 || count > 5)
    return { ok: false, message: 'Choose 0 to 5 payments.' }
  try {
    await admin.returnNextPayments(id, count)
  } catch (error) {
    return explain(error, 'bank-emulator')
  }
  refresh()
  if (count === 0) return { ok: true, message: 'The bank will settle every payment.' }
  return {
    ok: true,
    message: `The bank will return the next ${count === 1 ? 'payment' : `${count} payments`}.`,
  }
}

function explain(error: unknown, service: string): Result {
  if (error instanceof NoAnswerError) return { ok: false, message: `${service} did not answer. Try again.` }
  if (error instanceof ApiError) return { ok: false, message: `${service} refused: ${error.message}.` }
  throw error // includes the redirect for a session that has ended
}
