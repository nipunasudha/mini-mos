'use client'

import { useMemo, useState } from 'react'
import { describeMessage, type Message, repeats, topics, typeOf } from '@/lib/feed'
import { LocalTime } from './local-time'
import styles from './timeline.module.css'

const SHOWN = 100

export function Timeline({ messages, isAdmin }: { messages: Message[]; isAdmin: boolean }) {
  const [topic, setTopic] = useState('')
  const [client, setClient] = useState('')
  const again = useMemo(() => repeats(messages), [messages])
  const clients = useMemo(() => [...new Set(messages.map((m) => m.key))].filter(Boolean), [messages])
  const matching = messages.filter((m) => (!topic || m.topic === topic) && (!client || m.key === client))

  return (
    <section className={styles.timeline}>
      <div className={styles.head}>
        <h3>Kafka messages</h3>
        {isAdmin && (
          <div className={styles.filters}>
            <select aria-label="Show topic" value={topic} onChange={(e) => setTopic(e.target.value)}>
              <option value="">All topics</option>
              {topics.map((t) => (
                <option key={t}>{t}</option>
              ))}
            </select>
            <select aria-label="Show client" value={client} onChange={(e) => setClient(e.target.value)}>
              <option value="">All clients</option>
              {clients.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </div>
        )}
      </div>
      {matching.length === 0 ? (
        <p>
          No messages yet.{' '}
          {isAdmin ? 'They appear when a client deposits.' : 'Make a deposit to see the first ones.'}
        </p>
      ) : (
        <ol>
          {matching.slice(0, SHOWN).map((m) => (
            <li key={m.id} data-type={typeOf(m)} data-key={m.key}>
              <details>
                <summary>
                  <LocalTime iso={m.timestamp} />
                  <span className={styles.type}>{typeOf(m)}</span>
                  {again.has(m.id) && <span className={styles.repeat}>repeat</span>}
                  <span className={styles.what}>
                    {describeMessage(m)}
                    {isAdmin && <span className={styles.client}>{m.key}</span>}
                  </span>
                </summary>
                <dl>
                  <div>
                    <dt>Topic</dt>
                    <dd>
                      {m.topic}, partition {m.partition}, offset {m.offset}
                    </dd>
                  </div>
                  <div>
                    <dt>Key</dt>
                    <dd>{m.key || 'none'}</dd>
                  </div>
                  {Object.entries(m.headers ?? {}).map(([name, value]) => (
                    <div key={name}>
                      <dt>Header {name}</dt>
                      <dd>{value}</dd>
                    </div>
                  ))}
                </dl>
                <pre>{m.value === undefined ? m.text : JSON.stringify(m.value, null, 2)}</pre>
              </details>
            </li>
          ))}
        </ol>
      )}
      {matching.length > SHOWN && (
        <p>
          Showing the newest {SHOWN} of {matching.length}.
        </p>
      )}
    </section>
  )
}
