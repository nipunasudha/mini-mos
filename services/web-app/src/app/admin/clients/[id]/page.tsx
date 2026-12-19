import { notFound } from 'next/navigation'
import { Bills, Pots, Transactions } from '@/components/account'
import { clientAccount, clientTransactions, listClients, returnsLeft } from '@/lib/admin-api'
import { ApiError } from '@/lib/http'
import { ReturnsForm } from './returns-form'

export default async function AdminClient({ params }: { params: Promise<{ id: string }> }) {
  const id = decodeURIComponent((await params).id)
  const [account, txns, clients, left] = await Promise.all([
    clientAccount(id),
    clientTransactions(id),
    listClients(),
    returnsLeft(id).catch(() => null), // the bank being down must not hide the account
  ]).catch((error) => {
    if (error instanceof ApiError && error.status === 404) notFound()
    throw error
  })
  return (
    <div className="stack">
      <div>
        <h1>{clients.find((client) => client.client_id === id)?.name ?? id}</h1>
        <p className="quiet">{id}</p>
      </div>
      <ReturnsForm id={id} left={left} />
      <Pots pots={account.pots} />
      <Bills bills={account.bills} />
      <section>
        <h2>Transactions</h2>
        <Transactions txns={txns} />
      </section>
    </div>
  )
}
