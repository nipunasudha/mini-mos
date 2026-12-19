import { describe, expect, it } from 'vitest'
import { describeMessage, type Message, merge, repeats, tracksFor } from './feed'

let offset = 0
function message(
  at: number,
  type: string,
  extra: Partial<Message> = {},
  data: Record<string, unknown> = {},
): Message {
  offset++
  return {
    id: `payments/0/${offset}@${at}`,
    topic: 'payments',
    partition: 0,
    offset,
    key: 'c-1',
    timestamp: new Date(at).toISOString(),
    value: {
      event_id: `e-${offset}`,
      type,
      occurred_at: new Date(at - 100).toISOString(),
      client_id: 'c-1',
      data,
    },
    ...extra,
  }
}

describe('merge', () => {
  it('puts the newest first, whatever order they arrive in', () => {
    const [a, b, c] = [message(1000, 'a'), message(2000, 'b'), message(3000, 'c')]
    expect(merge([], [b, c, a])).toEqual([c, b, a])
    expect(merge([c, a], [b])).toEqual([c, b, a])
  })

  it('settles ties by when the event happened', () => {
    const first = message(1000, 'payment.requested')
    const second = message(1000, 'payment.sent')
    second.value = { ...second.value, occurred_at: new Date(999).toISOString() } as Message['value']
    expect(merge([], [second, first])).toEqual([second, first])
    expect(merge([], [first, second])).toEqual([second, first])
  })

  it('ignores messages it already has, as after a reconnect', () => {
    const [a, b] = [message(1000, 'a'), message(2000, 'b')]
    expect(merge([b, a], [a, b])).toEqual([b, a])
  })

  it('keeps the newest 500', () => {
    const many = Array.from({ length: 510 }, (_, i) => message(i, 'x'))
    const kept = merge([], many)
    expect(kept).toHaveLength(500)
    expect(kept[0]).toBe(many[509])
  })
})

describe('repeats', () => {
  it('marks only the later copy of an event on the same topic', () => {
    const original = message(1000, 'payment.sent')
    const copy = message(2000, 'payment.sent', { value: original.value })
    // The dead-letter copy has the same event ID on purpose. It was not delivered twice.
    const parked = message(3000, 'payment.sent', { topic: 'deposits.allocated.dlq', value: original.value })
    const text = message(4000, 'x', { value: undefined, text: 'not json' })
    expect(repeats(merge([], [original, copy, parked, text]))).toEqual(new Set([copy.id]))
  })
})

describe('tracksFor', () => {
  it.each([
    ['deposits.allocated', 'deposits.allocated', ['ledger-outbox', 'outbox-kafka', 'kafka-scheduler']],
    ['pots.shortfall', 'pots.shortfall', ['scheduler-kafka', 'kafka-notifier']],
    ['payments', 'payment.requested', ['scheduler-ledger']],
    ['payments', 'payment.sent', ['ledger-bank']],
    ['payments', 'payment.settled', ['bank-ledger']],
    ['payments', 'payment.returned', ['bank-ledger']],
    // The value is a copy of a deposit event, so the topic has to decide.
    ['deposits.allocated.dlq', 'deposits.allocated', ['scheduler-kafka']],
    ['payments', 'something.new', []],
  ])('%s %s', (topic, type, tracks) => {
    expect(tracksFor(message(1, type, { topic }))).toEqual(tracks)
  })
})

describe('describeMessage', () => {
  it('says what happened in one line', () => {
    const say = (type: string, data: Record<string, unknown>, extra: Partial<Message> = {}) =>
      describeMessage(
        message(1, type, { topic: type.startsWith('payment.') ? 'payments' : type, ...extra }, data),
      )
    const phone = { pot: 'phone', payee: 'Telco', amount_cents: 4500 }
    expect(say('deposits.allocated', { amount_cents: 250000, allocations: [{}, {}] })).toBe(
      '$2,500.00 split into pots',
    )
    expect(say('pots.shortfall', { pot: 'rent', needed_cents: 120000, available_cents: 60000 })).toBe(
      'Rent needs $1,200.00 and has $600.00',
    )
    expect(say('payment.requested', phone)).toBe('Phone bill, $45.00 to Telco')
    expect(say('payment.returned', { ...phone, reason: 'account_closed' })).toBe(
      'Phone bill, $45.00 to Telco: account closed',
    )
    expect(say('deposits.allocated.dlq', {}, { headers: { error: 'ledger down' } })).toBe(
      'Parked: ledger down',
    )
  })

  it('never fails on a message it does not understand', () => {
    expect(describeMessage(message(1, 'x', { value: undefined, text: 'not json' }))).toBe('not json')
    expect(describeMessage(message(1, 'something.new'))).toBe('')
    expect(describeMessage(message(1, 'payment.sent', { value: 42 as never }))).toBe('')
    expect(describeMessage(message(1, 'payment.sent', { value: { type: 'payment.sent' } as never }))).toBe('')
  })
})
