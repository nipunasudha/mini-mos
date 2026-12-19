import { capital } from './labels'
import { dollars } from './money'

// What observer sends, and the rules for showing it. No React and no network in here.

export type Message = {
  id: string
  topic: string
  partition: number
  offset: number
  key: string
  headers?: Record<string, string>
  timestamp: string // when it reached Kafka
  value?: {
    event_id: string
    type: string
    occurred_at: string
    client_id: string
    data: Record<string, unknown>
  }
  text?: string // a value that is not JSON
}

export type Status = 'up' | 'down' | 'unknown'
export type Consumer = {
  group: string
  members: number
  lag: number
  partitions: { topic: string; partition: number; committed: number; end: number; lag: number }[] | null
}

/** Clients get the first part only; observer leaves the rest out. */
export type SystemState = {
  at: string
  components: { name: string; status: Status }[]
  consumers: Consumer[] | null
  outbox_unpublished?: number | null
  ledger?: {
    outbox: { unpublished: number; oldest_unpublished_seconds: number }
    payments: { unsent: number; with_bank: number; oldest_pending_seconds: number }
    clearing_cents: number
    unbalanced_txns: number
  } | null
  bank?: import('./types').BankState | null
}

export const topics = ['deposits.allocated', 'payments', 'pots.shortfall', 'deposits.allocated.dlq'] as const

const KEEP = 500

function newestFirst(a: Message, b: Message) {
  return (
    Date.parse(b.timestamp) - Date.parse(a.timestamp) ||
    Date.parse(b.value?.occurred_at ?? '') - Date.parse(a.value?.occurred_at ?? '') ||
    0
  )
}

export function merge(known: Message[], arrived: Message[]): Message[] {
  const ids = new Set(known.map((m) => m.id))
  const fresh = arrived.filter((m) => !ids.has(m.id))
  return fresh.length === 0 ? known : [...known, ...fresh].sort(newestFirst).slice(0, KEEP)
}

/** IDs of messages whose event was already on the same topic: at-least-once delivery made visible. */
export function repeats(messages: Message[]): Set<string> {
  const seen = new Set<string>()
  const again = new Set<string>()
  for (const m of messages.toReversed()) {
    const event = m.value?.event_id
    if (!event) continue
    const key = `${m.topic} ${event}`
    if (seen.has(key)) again.add(m.id)
    seen.add(key)
  }
  return again
}

export type Track =
  | 'ledger-outbox'
  | 'outbox-kafka'
  | 'kafka-scheduler'
  | 'scheduler-kafka'
  | 'kafka-notifier'
  | 'scheduler-ledger'
  | 'ledger-bank'
  | 'bank-ledger'

/** The way a message, or the step it announces, went through the system. */
export function tracksFor(m: Message): Track[] {
  if (m.topic === 'deposits.allocated.dlq') return ['scheduler-kafka']
  switch (m.value?.type) {
    case 'deposits.allocated':
      return ['ledger-outbox', 'outbox-kafka', 'kafka-scheduler']
    case 'pots.shortfall':
      return ['scheduler-kafka', 'kafka-notifier']
    case 'payment.requested':
      return ['scheduler-ledger']
    case 'payment.sent':
      return ['ledger-bank']
    case 'payment.settled':
    case 'payment.returned':
      return ['bank-ledger']
  }
  return []
}

export const typeOf = (m: Message) =>
  m.topic === 'deposits.allocated.dlq' ? m.topic : (m.value?.type ?? 'Not JSON')

export function describeMessage(m: Message): string {
  if (m.topic === 'deposits.allocated.dlq') return `Parked: ${m.headers?.error ?? 'no reason given'}`
  const d = m.value?.data
  if (!d) return m.text ?? ''
  const pot = capital(String(d.pot ?? ''))
  const money = (field: string) => dollars(Number(d[field] ?? 0))
  switch (m.value?.type) {
    case 'deposits.allocated':
      return `${money('amount_cents')} split into pots`
    case 'pots.shortfall':
      return `${pot} needs ${money('needed_cents')} and has ${money('available_cents')}`
    case 'payment.requested':
    case 'payment.sent':
    case 'payment.settled':
    case 'payment.returned': {
      const why = d.reason ? `: ${String(d.reason).replaceAll('_', ' ')}` : ''
      return `${pot} bill, ${money('amount_cents')} to ${d.payee}${why}`
    }
  }
  return ''
}
