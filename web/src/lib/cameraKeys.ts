// A broadcast camera's select key: one printable character (kept in lower
// case) or a function key F1–F12. The server checks the same rules
// (src/internal/api/camerakeys.go); keep the reserved list in step with it.

/** Keys the broadcast page already uses, and what for. */
export const reservedKeys: Record<string, string> = {
  '-': 'zoom',
  '=': 'zoom',
  '+': 'zoom',
  _: 'zoom',
  f: 'focus',
  e: 'exposure mode',
  w: 'white balance',
  c: "the switcher's Cut",
  a: "the switcher's Auto",
  p: "the switcher's Preview",
  v: 'Show/Hide Controls',
}

const functionKey = /^[Ff]([1-9]|1[0-2])$/

/**
 * The stored form of a key (a KeyboardEvent.key or a saved key): F1–F12 as
 * is, one character in lower case; null if it can't be a camera key (a
 * space, Enter, an arrow, F13, two characters…).
 */
export function normalizeKey(key: string): string | null {
  if (functionKey.test(key)) return key.toUpperCase()
  if ([...key].length !== 1 || /\s/.test(key)) return null
  return key.toLowerCase()
}

/** How a key is shown: characters in upper case, F-keys as is. */
export const keyLabel = (key: string) => (key.length === 1 ? key.toUpperCase() : key)

/**
 * Why a key can't be used, or null if it can. others maps the other cameras'
 * keys to their names.
 */
export function keyProblem(key: string, others: Map<string, string>): string | null {
  const why = reservedKeys[key]
  if (why) return `${keyLabel(key)} is used for ${why}.`
  const other = others.get(key)
  if (other) return `${keyLabel(key)} is already used by ${other}.`
  return null
}
