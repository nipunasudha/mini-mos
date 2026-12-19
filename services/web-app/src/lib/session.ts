import { createHmac, timingSafeEqual } from 'node:crypto'

export type ClientSession = { role: 'client'; clientId: string; name: string }
export type AdminSession = { role: 'admin' }
export type Session = ClientSession | AdminSession

const sign = (body: string, key: Buffer) => createHmac('sha256', key).update(body).digest()

/** Signed, not encrypted: the browser may read it but cannot change it. */
export function sealSession(session: Session, key: Buffer): string {
  const body = Buffer.from(JSON.stringify(session)).toString('base64url')
  return `${body}.${sign(body, key).toString('base64url')}`
}

/** Returns null unless the token is ours, unchanged, and for this very role. */
export function openSession<R extends Session['role']>(
  token: string | undefined,
  role: R,
  key: Buffer,
): Extract<Session, { role: R }> | null {
  const [body, signature, ...rest] = (token ?? '').split('.')
  if (!body || !signature || rest.length > 0) return null
  const given = Buffer.from(signature, 'base64url')
  const wanted = sign(body, key)
  if (given.length !== wanted.length || !timingSafeEqual(given, wanted)) return null
  // The signature is good, so this is JSON that sealSession wrote.
  const session = JSON.parse(Buffer.from(body, 'base64url').toString()) as Session
  return session.role === role ? (session as Extract<Session, { role: R }>) : null
}
