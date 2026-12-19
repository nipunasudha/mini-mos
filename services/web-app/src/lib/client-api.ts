import 'server-only'
import { clientSession, requireClient } from './auth'
import * as ledger from './ledger'
import { forwardStream } from './observer'

// Everything the client side can do. Nothing here takes a client ID: it always comes from
// the session, so no page or form can ask for somebody else's money.

export const myAccount = async () => ledger.account((await requireClient()).clientId)
export const myTransactions = async () => ledger.transactions((await requireClient()).clientId)
export const depositToMe = async (key: string, cents: number) =>
  ledger.deposit((await requireClient()).clientId, key, cents)

export async function myStream(request: Request) {
  const session = await clientSession()
  if (!session) return new Response('signed out', { status: 401 })
  return forwardStream(`/v1/stream/clients/${encodeURIComponent(session.clientId)}`, request)
}

/** Money with the bank right now, or null if ledger-api does not answer: the panel must still show. */
export async function myMoneyInFlight(): Promise<number | null> {
  const { clientId } = await requireClient()
  const account = await ledger.account(clientId).catch(() => null)
  if (!account) return null
  return account.bills.filter((b) => b.status === 'processing').reduce((sum, b) => sum + b.amount_cents, 0)
}
