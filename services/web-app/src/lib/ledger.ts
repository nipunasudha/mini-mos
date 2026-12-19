import 'server-only'
import { call, json } from './http'
import type { Account, Bill, Client, Pot, Txn } from './types'

// Plain calls to ledger-api. They check nobody: use client-api or admin-api instead.
// A lint rule keeps every other file from importing this one.

const get = <T>(path: string) => call<T>(process.env.LEDGER_URL, path)
const client = (id: string) => `/v1/clients/${encodeURIComponent(id)}`

export const listClients = () => get<Client[]>('/v1/admin/clients')
export const transactions = (id: string) => get<Txn[]>(`${client(id)}/transactions?limit=100`)

export async function account(id: string): Promise<Account> {
  const [pots, bills] = await Promise.all([
    get<Pot[]>(`${client(id)}/pots`),
    get<Bill[]>(`${client(id)}/bills`),
  ])
  return { pots, bills }
}

export const deposit = (id: string, key: string, cents: number) =>
  call<unknown>(
    process.env.LEDGER_URL,
    `${client(id)}/deposits`,
    json('POST', { amount_cents: cents, source: 'web-demo' }, { 'Idempotency-Key': key }),
  )

export const createClient = (id: string, name: string) =>
  call<unknown>(process.env.LEDGER_URL, '/v1/admin/clients', json('POST', { client_id: id, name }))
