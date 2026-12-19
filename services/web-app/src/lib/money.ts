const MAX_CENTS = 100_000_00

/** Turns what somebody typed into whole cents, or null. It never goes through a decimal number. */
export function parseCents(text: string): number | null {
  const match = /^\$?(\d{1,3}(?:,\d{3})+|\d{1,9})(?:\.(\d{1,2}))?$/.exec(text.trim())
  if (!match) return null
  const whole = Number(match[1].replaceAll(',', ''))
  const cents = whole * 100 + Number((match[2] ?? '').padEnd(2, '0'))
  return cents >= 1 && cents <= MAX_CENTS ? cents : null
}

const format = new Intl.NumberFormat('en-AU', { style: 'currency', currency: 'AUD' })

export const dollars = (cents: number) => format.format(cents / 100)
