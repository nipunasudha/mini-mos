'use client'

/** Shown when a page's data could not be loaded. Next.js hides the details from the browser. */
export function Failed({ retry }: { error: unknown; retry: () => void }) {
  return (
    <div className="stack" role="alert">
      <h1>This page could not load</h1>
      <p>A service behind it did not answer.</p>
      <div>
        <button type="button" onClick={retry}>
          Try again
        </button>
      </div>
    </div>
  )
}
