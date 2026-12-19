'use client'

import type { ReactNode } from 'react'
import { type SystemState, topics } from '@/lib/feed'
import { dollars } from '@/lib/money'
import type { View } from './glass-panel'
import styles from './glass-panel.module.css'
import { LocalTime } from './local-time'

const about: Record<string, string> = {
  'ledger-api': 'Keeps the books. It is the only service that moves money, and it talks to the bank.',
  outbox: 'Events saved together with the change they describe, waiting to be sent to Kafka.',
  kafka: 'Carries the events between services. One client’s events stay in order within a topic.',
  'bill-scheduler': 'Reads every deposit, then asks ledger-api to pay the bills that are due.',
  notifier: 'Reads the shortfalls and reports pots that did not have enough for a bill.',
  'bank-emulator':
    'Plays the outside bank. It accepts a payment at once and reports the result about 2 seconds later.',
}

type Props = { name: string; state: SystemState | null; view: View; onClose: () => void }

export function Inspector({ name, state, view, onClose }: Props) {
  const { facts, raw } = inspect(name, state, view)
  return (
    <section className={styles.inspector} aria-label={`State of ${name}`}>
      <div className={styles.head}>
        <h3>{name}</h3>
        <button type="button" onClick={onClose}>
          Close
        </button>
      </div>
      <p>{about[name]}</p>
      {state === null ? (
        <p>Its state is unknown while the panel is disconnected.</p>
      ) : (
        <>
          <dl>
            {facts.map(([label, value]) => (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
          <details>
            <summary>Raw state</summary>
            <pre>{JSON.stringify(raw, null, 2)}</pre>
          </details>
        </>
      )}
    </section>
  )
}

/** What to show for a component. Anything the viewer may not see is simply not in `state`. */
function inspect(
  name: string,
  state: SystemState | null,
  view: View,
): { facts: [string, ReactNode][]; raw: unknown } {
  const component = state?.components.find((c) => c.name === name)
  const consumer = state?.consumers?.find((c) => c.group === name)
  const facts: [string, ReactNode][] = component ? [['Status', component.status]] : []
  if (consumer) {
    facts.push(['Copies reading', consumer.members], ['Messages still to read', consumer.lag])
    for (const p of consumer.partitions ?? []) {
      facts.push([
        `${p.topic}, partition ${p.partition}`,
        `${p.committed < 0 ? 'nothing read yet' : `read up to ${p.committed}`} of ${p.end}`,
      ])
    }
    return { facts, raw: consumer }
  }
  switch (name) {
    case 'ledger-api': {
      const ledger = state?.ledger
      if (ledger) {
        facts.push(
          ['Payments not sent yet', ledger.payments.unsent],
          ['Payments with the bank', ledger.payments.with_bank],
          ['Money held for the bank', dollars(ledger.clearing_cents)],
          [
            'Do the books balance?',
            ledger.unbalanced_txns === 0
              ? 'Yes, every transaction adds up to zero'
              : `No: ${ledger.unbalanced_txns} do not`,
          ],
        )
      } else if (view.side === 'client' && view.inFlightCents !== null) {
        facts.push(['Your money held for the bank', dollars(view.inFlightCents)])
      }
      if (view.side === 'client')
        facts.push([
          'Your entries',
          <a key="a" href="/client/transactions">
            See your transactions
          </a>,
        ])
      return { facts, raw: ledger ?? component }
    }
    case 'outbox': {
      const outbox = state?.ledger?.outbox
      const waiting = outbox?.unpublished ?? state?.outbox_unpublished
      facts.push(['Events waiting', waiting ?? 'unknown'])
      if (outbox)
        facts.push(['Oldest has waited', `${Math.round(outbox.oldest_unpublished_seconds)} seconds`])
      return { facts, raw: outbox ?? { unpublished: waiting } }
    }
    case 'kafka':
      facts.push(['Topics', topics.join(', ')])
      return { facts, raw: state?.consumers }
    case 'bank-emulator': {
      const bank = state?.bank
      if (!bank) return { facts, raw: component }
      const rules = bank.return_rules.map((r) => `${r.reference}: ${r.remaining}`).join(', ')
      facts.push(['Payments it will return', rules || 'none'])
      for (const p of bank.payments.slice(0, 5)) {
        facts.push([
          `${p.reference}, ${dollars(p.amount_cents)} to ${p.payee}`,
          p.status === 'accepted' ? (
            <>
              decides at <LocalTime iso={p.settle_at} />
            </>
          ) : (
            `${p.status}, ${p.notified_at ? 'ledger-api knows' : 'telling ledger-api'}`
          ),
        ])
      }
      return { facts, raw: bank }
    }
  }
  return { facts, raw: component }
}
