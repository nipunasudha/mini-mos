import 'server-only'
import { randomBytes } from 'node:crypto'
import { adminSession, requireAdmin } from './auth'
import { call, json } from './http'
import * as ledger from './ledger'
import { forwardStream } from './observer'
import type { BankState } from './types'

// Everything the admin side can do. Each function checks the session itself, because a
// server action can be called without opening the page it belongs to.

export async function listClients() {
  await requireAdmin()
  return ledger.listClients()
}

export async function clientAccount(id: string) {
  await requireAdmin()
  return ledger.account(id)
}

export async function clientTransactions(id: string) {
  await requireAdmin()
  return ledger.transactions(id)
}

export async function createClient(name: string) {
  await requireAdmin()
  const id = `c-${randomBytes(4).toString('hex')}`
  await ledger.createClient(id, name)
  return id
}

/** How many of this client's next payments the bank will send back. */
export async function returnsLeft(id: string) {
  await requireAdmin()
  const bank = await call<BankState>(process.env.BANK_URL, '/v1/admin/state')
  return bank.return_rules.find((rule) => rule.reference === id)?.remaining ?? 0
}

export async function returnNextPayments(id: string, count: number) {
  await requireAdmin()
  await call(process.env.BANK_URL, `/v1/admin/returns/${encodeURIComponent(id)}`, json('PUT', { count }))
}

export async function everyStream(request: Request) {
  if (!(await adminSession())) return new Response('signed out', { status: 401 })
  return forwardStream('/v1/stream/all', request)
}
