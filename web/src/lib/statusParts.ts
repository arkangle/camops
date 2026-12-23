import type { CameraApi } from '@/lib/api'
import { ApiError } from '@arkangle/govue-web'
import type { Status } from '@/types'

/** A slice of the live status that one API call can re-read. */
export type StatusPart = 'power' | 'pantilt' | 'zoom' | 'focus' | 'ae' | 'wb' | 'mirror' | 'flip'

/** The Status fields each part covers, and the `unavailable` key /status uses for it. */
export const partFields: Record<StatusPart, { fields: (keyof Status)[]; key: string }> = {
  power: { fields: ['power'], key: 'power' },
  pantilt: { fields: ['pan', 'tilt'], key: 'pantilt' },
  zoom: { fields: ['zoom'], key: 'zoom' },
  focus: { fields: ['focus_mode', 'focus'], key: 'focus' },
  ae: { fields: ['ae_mode'], key: 'ae_mode' },
  wb: { fields: ['wb_mode'], key: 'wb_mode' },
  mirror: { fields: ['mirror'], key: 'mirror' },
  flip: { fields: ['flip'], key: 'flip' },
}

/** Reads one part through its own endpoint, shaped as Status fields. */
export async function readPart(api: CameraApi, part: StatusPart): Promise<Partial<Status>> {
  switch (part) {
    case 'power':
      return { power: (await api.getPower()).state }
    case 'pantilt': {
      const r = await api.getPanTilt()
      return { pan: r.pan, tilt: r.tilt }
    }
    case 'zoom':
      return { zoom: (await api.getZoom()).position }
    case 'focus': {
      const r = await api.getFocus()
      return { focus_mode: r.mode, focus: r.position }
    }
    case 'ae':
      return { ae_mode: (await api.getExposureMode()).mode }
    case 'wb':
      return { wb_mode: (await api.getWBMode()).mode }
    case 'mirror':
      return { mirror: (await api.getMirror()).state }
    case 'flip':
      return { flip: (await api.getFlip()).state }
  }
}

/** The parts a broadcast tile shows. */
export const ptzfParts: StatusPart[] = ['pantilt', 'zoom', 'focus', 'ae', 'wb']

/** A Status with nothing known yet. */
export const emptyStatus: Status = {
  power: null,
  zoom: null,
  focus_mode: null,
  focus: null,
  pan: null,
  tilt: null,
  wb_mode: null,
  ae_mode: null,
  mirror: null,
  flip: null,
}

/**
 * Merges settled part reads into a status. A read the camera refused (409)
 * clears its fields and is listed in `unavailable`, as /status reports it;
 * any other failure (timeout, network) keeps the last known values.
 */
export function mergeParts(old: Status, parts: StatusPart[], results: PromiseSettledResult<Partial<Status>>[]): Status {
  const next: Status = { ...old }
  const unavailable = { ...old.unavailable }
  results.forEach((r, i) => {
    const { fields, key } = partFields[parts[i]!]
    if (r.status === 'fulfilled') {
      Object.assign(next, r.value)
      delete unavailable[key]
    } else if (r.reason instanceof ApiError && r.reason.status === 409) {
      for (const f of fields) (next as unknown as Record<string, unknown>)[f] = null
      unavailable[key] = r.reason.message
    }
  })
  next.unavailable = Object.keys(unavailable).length ? unavailable : undefined
  return next
}

/**
 * Merges a server-read Status that covers the tile parts (a button recall's
 * result) into a cached one: each part takes the new values, or null with its
 * reason when the camera wouldn't report it.
 */
export function mergeTileStatus(old: Status, st: Status): Status {
  const next: Status = { ...old }
  const unavailable = { ...old.unavailable }
  for (const part of ptzfParts) {
    const { fields, key } = partFields[part]
    // /status names focus mode and position separately; the tile part is one.
    const reason = st.unavailable?.[key] ?? (part === 'focus' ? st.unavailable?.focus_mode : undefined)
    for (const f of fields) (next as unknown as Record<string, unknown>)[f] = st[f] ?? null
    if (reason) unavailable[key] = reason
    else delete unavailable[key]
  }
  next.unavailable = Object.keys(unavailable).length ? unavailable : undefined
  return next
}

/** Reads only the given parts (in parallel); throws if every read fails. */
export async function readStatusParts(api: CameraApi, parts: StatusPart[], base: Status = emptyStatus): Promise<Status> {
  const results = await Promise.allSettled(parts.map((p) => readPart(api, p)))
  const failed = results.filter((r): r is PromiseRejectedResult => r.status === 'rejected')
  if (failed.length === results.length && failed[0]) throw failed[0].reason
  return mergeParts(base, parts, results)
}
