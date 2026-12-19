import { Bills, Pots } from '@/components/account'
import { myAccount } from '@/lib/client-api'
import { DepositForm } from './deposit-form'

export default async function ClientHome() {
  const { pots, bills } = await myAccount()
  return (
    <div className="stack">
      <h1>Pots and bills</h1>
      <DepositForm />
      <Pots pots={pots} />
      <Bills bills={bills} />
    </div>
  )
}
