/** "Loading…" while data comes in, or the error when it failed. */
export function Loading({ error }: { error?: string }) {
  return error ? <div className="error">{error}</div> : <p className="mute">Loading…</p>;
}

/** A whole page that is still loading (Suspense fallbacks, session checks). */
export function PageLoading() {
  return <div className="page mute">Loading…</div>;
}
