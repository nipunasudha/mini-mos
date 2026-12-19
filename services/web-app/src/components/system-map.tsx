'use client'

import type { KeyboardEvent } from 'react'
import type { Status, SystemState, Track } from '@/lib/feed'
import { topics } from '@/lib/feed'
import { dollars } from '@/lib/money'
import type { View } from './glass-panel'
import styles from './system-map.module.css'
import type { Pulse } from './use-feed'

// A fixed drawing on a 480 by 284 grid. Every path runs the way the messages go.
const paths: Record<Track, string> = {
  'ledger-outbox': 'M130 56H160',
  'outbox-kafka': 'M244 56H272',
  'kafka-scheduler': 'M290 140V196',
  'scheduler-kafka': 'M312 204V148',
  'kafka-notifier': 'M412 140V196',
  'scheduler-ledger': 'M226 204V160Q226 148 214 148H120Q108 148 108 136V96',
  'ledger-bank': 'M36 88V196',
  'bank-ledger': 'M64 204V96',
}

type Node = { name: string; label: string; x: number; y: number; w: number; status: Status; figure?: string }

type Props = {
  view: View
  state: SystemState | null
  pulses: Pulse[]
  selected: string | null
  onSelect: (name: string) => void
}

export function SystemMap({ view, state, pulses, selected, onSelect }: Props) {
  const status = (name: string): Status => state?.components.find((c) => c.name === name)?.status ?? 'unknown'
  const lag = (group: string) => {
    const consumer = state?.consumers?.find((c) => c.group === group)
    return consumer && `${consumer.lag} behind`
  }
  const waiting = state?.ledger?.outbox.unpublished ?? state?.outbox_unpublished
  const inFlight = view.side === 'client' ? view.inFlightCents : state?.ledger?.clearing_cents

  const nodes: Node[] = [
    { name: 'ledger-api', label: 'ledger-api', x: 12, y: 24, w: 118, status: status('ledger-api') },
    {
      name: 'outbox',
      label: 'outbox',
      x: 168,
      y: 24,
      w: 76,
      status: waiting == null ? 'unknown' : 'up',
      figure: waiting == null ? undefined : `${waiting} waiting`,
    },
    {
      name: 'bank-emulator',
      label: 'bank',
      x: 12,
      y: 204,
      w: 130,
      status: status('bank-emulator'),
      figure: inFlight == null ? undefined : `${dollars(inFlight)} held`,
    },
    {
      name: 'bill-scheduler',
      label: 'bill-scheduler',
      x: 176,
      y: 204,
      w: 152,
      status: status('bill-scheduler'),
      figure: lag('bill-scheduler'),
    },
    {
      name: 'notifier',
      label: 'notifier',
      x: 352,
      y: 204,
      w: 116,
      status: status('notifier'),
      figure: lag('notifier'),
    },
  ]

  return (
    <svg className={styles.map} viewBox="0 0 480 284" aria-label="Map of the system">
      <defs>
        <marker id="end" viewBox="0 0 6 6" refX="1" refY="3" markerWidth="2" markerHeight="2" orient="auto">
          <path d="M0 0L6 3L0 6z" fill="context-stroke" />
        </marker>
      </defs>
      {Object.entries(paths).map(([track, d]) => (
        <path key={track} d={d} className={styles.track} markerEnd="url(#end)" />
      ))}
      {pulses.flatMap((pulse) =>
        pulse.tracks.map((track, step) => (
          <path
            key={`${pulse.id} ${track}`}
            d={paths[track]}
            className={styles.lit}
            data-lit={track}
            style={{ animationDelay: `${step * 300}ms` }}
            markerEnd="url(#end)"
          />
        )),
      )}
      <Plate
        name="kafka"
        x={280}
        y={8}
        w={188}
        h={132}
        selected={selected}
        onSelect={onSelect}
        says={status('kafka')}
      >
        <text x={292} y={30} className={styles.name}>
          Kafka
        </text>
        <StatusText x={456} y={30} status={status('kafka')} />
        {topics.map((topic, i) => {
          const lit = pulses.some((pulse) => pulse.topic === topic)
          return (
            <g key={topic} data-topic-lit={lit ? topic : undefined}>
              <circle cx={297} cy={50 + i * 23} r={5} className={lit ? styles.lampOn : styles.lamp} />
              <text x={310} y={54.5 + i * 23}>
                {topic}
              </text>
            </g>
          )
        })}
      </Plate>
      {nodes.map(({ name, label, x, y, w, status, figure }) => (
        <Plate
          key={name}
          name={name}
          x={x}
          y={y}
          w={w}
          h={64}
          selected={selected}
          onSelect={onSelect}
          says={[name === 'outbox' ? '' : status, figure].filter(Boolean).join(', ')}
        >
          <text x={x + 10} y={y + 20} className={styles.name}>
            {label}
          </text>
          {name !== 'outbox' && <StatusText x={x + 10} y={y + 37} status={status} start />}
          <text x={x + 10} y={y + (name === 'outbox' ? 37 : 54)} className={styles.figure}>
            {figure}
          </text>
        </Plate>
      ))}
    </svg>
  )
}

function StatusText({ x, y, status, start }: { x: number; y: number; status: Status; start?: boolean }) {
  return (
    <text x={x} y={y} textAnchor={start ? 'start' : 'end'} className={styles[status]}>
      {status}
    </text>
  )
}

type PlateProps = {
  name: string
  x: number
  y: number
  w: number
  h: number
  says: string
  selected: string | null
  onSelect: (name: string) => void
  children: React.ReactNode
}

function Plate({ name, x, y, w, h, says, selected, onSelect, children }: PlateProps) {
  const pick = (event: KeyboardEvent) => {
    if (event.key !== 'Enter' && event.key !== ' ') return
    event.preventDefault()
    onSelect(name)
  }
  return (
    // biome-ignore lint/a11y/useSemanticElements: SVG has no button element
    <g
      role="button"
      tabIndex={0}
      aria-pressed={selected === name}
      aria-label={says ? `${name}: ${says}` : name}
      className={styles.plate}
      onClick={() => onSelect(name)}
      onKeyDown={pick}
    >
      <rect x={x} y={y} width={w} height={h} rx={4} />
      {children}
    </g>
  )
}
