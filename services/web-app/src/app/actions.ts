'use server'

import { redirect } from 'next/navigation'
import { signIn } from '@/lib/auth'
import { clientsToChooseFrom } from '@/lib/sign-in'

export async function signInAsClient(form: FormData) {
  const client = (await clientsToChooseFrom()).find((c) => c.client_id === form.get('client_id'))
  if (!client) redirect('/')
  await signIn({ role: 'client', clientId: client.client_id, name: client.name })
  redirect('/client')
}

export async function signInAsAdmin() {
  await signIn({ role: 'admin' })
  redirect('/admin')
}
