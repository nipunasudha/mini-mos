'use client'

import { useSyncExternalStore } from 'react'

const never = () => () => {}

/** The server does not know the viewer's time zone, so the time appears once the browser takes over. */
export function LocalTime({ iso, withDate = false }: { iso: string; withDate?: boolean }) {
  const text = useSyncExternalStore(
    never,
    () =>
      new Date(iso).toLocaleString('en-AU', {
        ...(withDate && { day: 'numeric', month: 'short' }),
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hourCycle: 'h23',
      }),
    () => '',
  )
  return <time dateTime={iso}>{text}</time>
}
