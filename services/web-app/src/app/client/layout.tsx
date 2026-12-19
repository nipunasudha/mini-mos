import type { ReactNode } from 'react'
import { Refresher } from '@/components/refresher'
import { Shell } from '@/components/shell'
import { requireClient } from '@/lib/auth'
import { signOutClient } from './actions'

export default async function ClientLayout({ children }: { children: ReactNode }) {
  const { name } = await requireClient()
  return (
    <Shell
      side="client"
      who={`Client: ${name}`}
      links={[
        { href: '/client', text: 'Pots and bills' },
        { href: '/client/transactions', text: 'Transactions' },
      ]}
      signOut={signOutClient}
    >
      <Refresher />
      {children}
    </Shell>
  )
}
