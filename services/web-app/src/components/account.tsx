import { accountLabel, capital, dueDate, txnLabel } from '@/lib/labels'
import { dollars } from '@/lib/money'
import type { Bill, Pot, Txn } from '@/lib/types'
import styles from './account.module.css'
import { LocalTime } from './local-time'

const billStatus = { scheduled: 'Scheduled', processing: 'With the bank', paid: 'Paid' } as const

export function Pots({ pots }: { pots: Pot[] }) {
  return (
    <section>
      <h2>Pots</h2>
      <dl className={styles.pots}>
        {pots.map((pot) => (
          <div key={pot.pot} data-pot={pot.pot}>
            <dt>{capital(pot.pot)}</dt>
            <dd>{dollars(pot.balance_cents)}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

export function Bills({ bills }: { bills: Bill[] }) {
  return (
    <section>
      <h2>Bills</h2>
      <p className="quiet">
        When a deposit arrives, every bill due in the next 7 days is paid if its pot has enough.
      </p>
      <table>
        <thead>
          <tr>
            <th scope="col">Payee</th>
            <th scope="col">Pot</th>
            <th scope="col">Due</th>
            <th scope="col">Status</th>
            <th scope="col" className="amount">
              Amount
            </th>
          </tr>
        </thead>
        <tbody>
          {bills.map((bill) => (
            <tr key={bill.bill_id} data-bill={bill.pot} data-status={bill.status}>
              <td>{bill.payee}</td>
              <td>{capital(bill.pot)}</td>
              <td>{dueDate(bill.due_date)}</td>
              <td className={bill.status === 'paid' ? 'good' : undefined}>
                {billStatus[bill.status]}
                {bill.attempt > 0 && (
                  <span className="quiet">
                    {' '}
                    (returned {bill.attempt === 1 ? 'once' : `${bill.attempt} times`})
                  </span>
                )}
              </td>
              <td className="amount">{dollars(bill.amount_cents)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

export function Transactions({ txns }: { txns: Txn[] }) {
  if (txns.length === 0) return <p>No money has moved yet. A deposit will show up here.</p>
  return (
    <table>
      <thead>
        <tr>
          <th scope="col">What happened</th>
          <th scope="col">Account</th>
          <th scope="col" className="amount">
            Change
          </th>
        </tr>
      </thead>
      {txns.map((txn) => (
        <tbody key={txn.txn_id}>
          {txn.entries.map((entry, i) => (
            <tr key={entry.account_id}>
              {i === 0 && (
                <td rowSpan={txn.entries.length}>
                  {txnLabel[txn.kind]}
                  <br />
                  <span className="quiet">
                    <LocalTime iso={txn.created_at} withDate />
                  </span>
                </td>
              )}
              <td>
                {accountLabel(entry.account_id)} <span className="quiet">{entry.account_id}</span>
              </td>
              <td className="amount">
                {entry.amount_cents > 0 && '+'}
                {dollars(entry.amount_cents)}
              </td>
            </tr>
          ))}
        </tbody>
      ))}
    </table>
  )
}
