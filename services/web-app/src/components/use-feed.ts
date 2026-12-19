'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { type Message, merge, type SystemState, type Track, tracksFor } from '@/lib/feed'

export type Pulse = { id: string; topic: string; tracks: Track[] }

const PULSE_MS = 2500 // how long one message keeps its way through the map lit
const RETRY_MS = 3000
const FALLBACK_MS = 5000

/** Follows the live stream, and keeps the page beside the panel up to date with it. */
export function useFeed(url: string) {
  const router = useRouter()
  const [messages, setMessages] = useState<Message[]>([])
  const [state, setState] = useState<SystemState | null>(null)
  const [pulses, setPulses] = useState<Pulse[]>([])
  const [live, setLive] = useState(false)
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>())

  useEffect(() => {
    const pending = timers.current
    const later = (run: () => void, ms: number) => {
      const timer = setTimeout(() => {
        pending.delete(timer)
        run()
      }, ms)
      pending.add(timer)
    }
    let source: EventSource
    let refreshing = false

    function connect() {
      // Until `ready`, these are old messages: they are shown at once and light nothing.
      let replay: Message[] | null = []
      source = new EventSource(url)
      source.addEventListener('message', (event) => {
        const message = JSON.parse(event.data) as Message
        if (replay) {
          replay.push(message)
          return
        }
        setMessages((known) => merge(known, [message]))
        const pulse = { id: message.id, topic: message.topic, tracks: tracksFor(message) }
        setPulses((all) => [...all, pulse])
        later(() => setPulses((all) => all.filter((p) => p !== pulse)), PULSE_MS)
        if (!refreshing) {
          refreshing = true // several messages often arrive together: one reload covers them
          later(() => {
            refreshing = false
            router.refresh()
          }, 250)
        }
      })
      source.addEventListener('ready', () => {
        const old = replay ?? []
        replay = null
        setMessages((known) => merge(known, old))
        setLive(true)
        router.refresh() // something may have changed while we were away
      })
      source.addEventListener('state', (event) => setState(JSON.parse(event.data)))
      source.onerror = () => {
        // The browser would not try again after an error answer, so always start afresh.
        source.close()
        setLive(false)
        setState(null)
        later(connect, RETRY_MS)
      }
    }

    connect()
    return () => {
      source.close()
      for (const timer of pending) clearTimeout(timer)
      pending.clear()
    }
  }, [url, router])

  // The pages must keep working without the panel.
  useEffect(() => {
    if (live) return
    const timer = setInterval(() => document.hidden || router.refresh(), FALLBACK_MS)
    return () => clearInterval(timer)
  }, [live, router])

  return { messages, state, pulses, live }
}
