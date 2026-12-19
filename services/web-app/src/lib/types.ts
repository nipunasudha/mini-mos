// The shapes ledger-api and bank-emulator answer with.
export type Pot = { pot: string; balance_cents: number }
export type Bill = {
  bill_id: string
  pot: string
  payee: string
  amount_cents: number
  due_date: string
  status: 'scheduled' | 'processing' | 'paid'
  attempt: number
}
export type Entry = { account_id: string; amount_cents: number }
export type Txn = {
  txn_id: string
  kind: 'deposit' | 'payment' | 'settlement' | 'return'
  created_at: string
  entries: Entry[]
}
export type Client = { client_id: string; name: string; created_at: string }
export type Account = { pots: Pot[]; bills: Bill[] }
export type BankPayment = {
  payment_id: string
  reference: string
  payee: string
  amount_cents: number
  status: 'accepted' | 'settled' | 'returned'
  reason?: string
  created_at: string
  settle_at: string
  notified_at?: string
}
export type BankState = { payments: BankPayment[]; return_rules: { reference: string; remaining: number }[] }

/** What a form action tells the page. */
export type Result = { ok: boolean; message: string } | null
