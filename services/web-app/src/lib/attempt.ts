export type Attempt = { key: string; cents: number }

/**
 * The idempotency key for a deposit. `unfinished` is the last attempt if we never learned
 * that it worked: trying the same amount again must reuse its key, or the money could be
 * added twice. Pass null after a success.
 */
export function attemptFor(unfinished: Attempt | null, cents: number, newKey: () => string): Attempt {
  return unfinished?.cents === cents ? unfinished : { key: newKey(), cents }
}
