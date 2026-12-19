import { Transactions } from '@/components/account'
import { myTransactions } from '@/lib/client-api'

export default async function ClientTransactions() {
  const txns = await myTransactions()
  return (
    <div className="stack">
      <h1>Transactions</h1>
      <section>
        <p className="quiet">
          Every movement is written down twice, as money leaving one account and reaching another, so each one
          adds up to zero.
        </p>
        <Transactions txns={txns} />
      </section>
    </div>
  )
}
