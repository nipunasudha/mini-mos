import 'server-only'

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message)
  }
}

/** The service did not answer, so we cannot know whether a change happened. */
export class NoAnswerError extends Error {}

export async function call<T>(base: string | undefined, path: string, init?: RequestInit): Promise<T> {
  if (!base) throw new Error('LEDGER_URL, BANK_URL and OBSERVER_URL must be set')
  let response: Response
  try {
    // no-store: balances and bills must never come from a cache.
    response = await fetch(base + path, { ...init, cache: 'no-store', signal: AbortSignal.timeout(5000) })
  } catch (cause) {
    throw new NoAnswerError(`no answer from ${base}${path}`, { cause })
  }
  if (!response.ok) {
    const body = await response.json().catch(() => ({}))
    throw new ApiError(response.status, body.error ?? 'unknown', body.message ?? `status ${response.status}`)
  }
  return (response.status === 204 ? null : await response.json()) as T
}

export const json = (method: string, body: unknown, headers?: Record<string, string>): RequestInit => ({
  method,
  headers: { 'Content-Type': 'application/json', ...headers },
  body: JSON.stringify(body),
})
