import 'server-only'

// Passes observer's stream on to the browser. It checks nobody: use client-api or admin-api.
export async function forwardStream(path: string, request: Request): Promise<Response> {
  // Stops waiting for an answer after 5 seconds, but lets an answered stream run on. When the
  // browser leaves, request.signal closes our side too.
  const noAnswer = new AbortController()
  const timer = setTimeout(() => noAnswer.abort(), 5000)
  try {
    const upstream = await fetch(process.env.OBSERVER_URL + path, {
      cache: 'no-store',
      signal: AbortSignal.any([request.signal, noAnswer.signal]),
    })
    if (!upstream.ok || !upstream.body) return new Response('observer is not ready', { status: 503 })
    return new Response(upstream.body, {
      headers: {
        'Content-Type': 'text/event-stream',
        // no-transform: compressing the stream would hold messages back.
        'Cache-Control': 'no-store, no-transform',
      },
    })
  } catch {
    return new Response('observer did not answer', { status: 503 })
  } finally {
    clearTimeout(timer)
  }
}
