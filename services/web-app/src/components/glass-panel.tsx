'use client'

import { useState } from 'react'
import styles from './glass-panel.module.css'
import { Inspector } from './inspector'
import { SystemMap } from './system-map'
import { Timeline } from './timeline'
import { useFeed } from './use-feed'

export type View = { side: 'admin' } | { side: 'client'; inFlightCents: number | null }

export function GlassPanel({ view }: { view: View }) {
  const { messages, state, pulses, live } = useFeed(`/${view.side}/stream`)
  const [open, setOpen] = useState(true)
  const [selected, setSelected] = useState<string | null>(null)

  return (
    <aside className={styles.panel} aria-label="Inside mini-MOS" data-open={open}>
      <div className={styles.head}>
        <h2>Inside mini-MOS</h2>
        <p role="status" data-live={live} className={styles.live}>
          {live ? 'Live' : 'Disconnected, trying again'}
        </p>
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Hide' : 'Show'}
        </button>
      </div>
      {open && (
        <>
          <SystemMap view={view} state={state} pulses={pulses} selected={selected} onSelect={setSelected} />
          {selected ? (
            <Inspector name={selected} state={state} view={view} onClose={() => setSelected(null)} />
          ) : (
            <p className={styles.hint}>Select a part of the map to see its state.</p>
          )}
          <Timeline messages={messages} isAdmin={view.side === 'admin'} />
        </>
      )}
    </aside>
  )
}
