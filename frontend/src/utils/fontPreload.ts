/**
 * Webfont load helpers shared by app startup and the terminal.
 *
 * Bundled webfonts (`@fontsource-variable/jetbrains-mono` → the
 * 'JetBrains Mono Variable' family used by --font-mono and the default
 * terminal font) load lazily: the fetch only starts once DOM text actually
 * uses the face. `document.fonts.ready` is NOT a reliable "font is loaded"
 * signal here — it resolves when every *already in-flight* load finishes, so
 * if it is checked before the first DOM usage kicks the fetch off (typical on
 * a cold start where the UI body doesn't use monospace), it resolves
 * immediately and anything measuring with the face reads fallback metrics.
 *
 * `document.fonts.load()` fixes this: it both triggers and awaits the fetch
 * for the given face, deterministically.
 */

// CSS generic families — never webfonts, `fonts.load()` on them is a no-op
// or throws, and they must not be requested.
const GENERIC_FAMILIES = new Set([
  'monospace', 'sans-serif', 'serif', 'cursive', 'fantasy',
  'system-ui', 'ui-monospace', 'math',
])

/** Split a CSS font-family stack into bare quoted-stripped family names,
 * dropping generics. `"JetBrains Mono Variable", Consolas, monospace` →
 * `['JetBrains Mono Variable', 'Consolas']`. */
export function splitFontFamilies(stack: string): string[] {
  return (stack || '')
    .split(',')
    .map(v => v.trim().replace(/^["']|["']$/g, ''))
    .filter(v => v && !GENERIC_FAMILIES.has(v.toLowerCase()))
}

// Faces already handed to fonts.load() this session. Requesting a face twice
// is harmless (the second call resolves against the pending/existing load),
// but the cache keeps repeated attachTerminal tab switches from churning
// promises. A failed load removes itself so a later attach can retry.
const requestedFaces = new Set<string>()

/**
 * Kick off and await the load of every webfont family in `stack` at
 * `sizePx`/`weight`. Resolves once all faces are loaded (or failed — load
 * errors are swallowed; the face simply keeps falling back). Returns a
 * resolved promise when the FontFaceSet API is unavailable (tests, old
 * engines), so callers can gate unconditionally.
 */
export function ensureFontsLoaded(stack: string, sizePx: number, weight: number): Promise<void> {
  const fonts = typeof document !== 'undefined' ? document.fonts : null
  if (!fonts || typeof fonts.load !== 'function') return Promise.resolve()
  const loads: Promise<unknown>[] = []
  for (const family of splitFontFamilies(stack)) {
    const face = `${weight} ${sizePx}px "${family}"`
    if (requestedFaces.has(face)) continue
    requestedFaces.add(face)
    loads.push(
      fonts.load(face).catch(() => { requestedFaces.delete(face) })
    )
  }
  if (!loads.length) return Promise.resolve()
  return Promise.all(loads).then(() => {})
}
