import type { ReactNode } from 'react'
import { Refresher } from '@/components/refresher'
import { Shell } from '@/components/shell'
import { requireAdmin } from '@/lib/auth'
import { signOutAdmin } from './actions'

export default async function AdminLayout({ children }: { children: ReactNode }) {
  await requireAdmin()
  return (
    <Shell side="admin" who="Admin" links={[{ href: '/admin', text: 'Clients' }]} signOut={signOutAdmin}>
      <Refresher />
      {children}
    </Shell>
  )
}
