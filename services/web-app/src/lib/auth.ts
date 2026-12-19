import 'server-only'
import { randomBytes } from 'node:crypto'
import { cookies } from 'next/headers'
import { redirect } from 'next/navigation'
import { type AdminSession, type ClientSession, openSession, type Session, sealSession } from './session'

// Made at startup, so there is no secret to keep in a public repo. A restart signs everyone
// out, and two copies of the app would not accept each other's sessions: run one.
// It lives on globalThis because Next.js can load this file more than once.
const store = globalThis as { sessionKey?: Buffer }
store.sessionKey ??= randomBytes(32)
const key = store.sessionKey

// Each cookie is sent only to its own side. That keeps the two apart, and lets one browser
// be the client in one tab and the admin in another.
const cookieFor = {
  client: { name: 'client_session', path: '/client' },
  admin: { name: 'admin_session', path: '/admin' },
}

export async function signIn(session: Session) {
  const { name, path } = cookieFor[session.role]
  // Not `secure`: the app is only used over plain http on localhost. Change that before it
  // ever gets a public address.
  ;(await cookies()).set(name, sealSession(session, key), { path, httpOnly: true, sameSite: 'lax' })
}

export async function signOut(role: Session['role']) {
  const { name, path } = cookieFor[role]
  ;(await cookies()).set(name, '', { path, maxAge: 0 })
  redirect('/')
}

export async function clientSession(): Promise<ClientSession | null> {
  return openSession((await cookies()).get(cookieFor.client.name)?.value, 'client', key)
}

export async function adminSession(): Promise<AdminSession | null> {
  return openSession((await cookies()).get(cookieFor.admin.name)?.value, 'admin', key)
}

export const requireClient = async () => (await clientSession()) ?? redirect('/')
export const requireAdmin = async () => (await adminSession()) ?? redirect('/')
