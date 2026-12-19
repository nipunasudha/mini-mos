'use client'

import { useRouter } from 'next/navigation'
import { useEffect } from 'react'

/** Reloads the page's data every 5 seconds while the tab is visible. */
export function Refresher() {
  const router = useRouter()
  useEffect(() => {
    const timer = setInterval(() => document.hidden || router.refresh(), 5000)
    return () => clearInterval(timer)
  }, [router])
  return null
}
