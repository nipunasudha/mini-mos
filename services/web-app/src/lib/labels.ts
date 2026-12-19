/** Plain words for a ledger account such as `c-1001:phone` or `external:clearing`. */
export function accountLabel(accountId: string): string {
  switch (accountId) {
    case 'external:income':
      return 'Income'
    case 'external:clearing':
      return 'Held for the bank'
    case 'external:payees':
      return 'Payees'
  }
  const pot = accountId.slice(accountId.indexOf(':') + 1)
  return `${capital(pot)} pot`
}

export const capital = (word: string) => word.charAt(0).toUpperCase() + word.slice(1)

export const txnLabel = {
  deposit: 'Deposit split into pots',
  payment: 'Bill payment sent to the bank',
  settlement: 'Bill paid',
  return: 'Payment returned to the pot',
} as const

/** A due date has no time zone, so it must not shift by a day. */
export const dueDate = (date: string) =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString('en-AU', {
    day: 'numeric',
    month: 'short',
    timeZone: 'UTC',
  })
