import type { ReactNode } from 'react'
import { Shell } from '@/components/shell'
import { requireClient } from '@/lib/auth'
import { myMoneyInFlight } from '@/lib/client-api'
import { signOutClient } from './actions'

export default async function ClientLayout({ children }: { children: ReactNode }) {
  const { name } = await requireClient()
  return (
    <Shell
      view={{ side: 'client', inFlightCents: await myMoneyInFlight() }}
      who={`Client: ${name}`}
      links={[
        { href: '/client', text: 'Pots and bills' },
        { href: '/client/transactions', text: 'Transactions' },
      ]}
      signOut={signOutClient}
    >
      {children}
    </Shell>
  )
}
