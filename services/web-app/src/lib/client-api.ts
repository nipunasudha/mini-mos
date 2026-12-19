import 'server-only'
import { requireClient } from './auth'
import * as ledger from './ledger'

// Everything the client side can do. Nothing here takes a client ID: it always comes from
// the session, so no page or form can ask for somebody else's money.

export const myAccount = async () => ledger.account((await requireClient()).clientId)
export const myTransactions = async () => ledger.transactions((await requireClient()).clientId)
export const depositToMe = async (key: string, cents: number) =>
  ledger.deposit((await requireClient()).clientId, key, cents)
