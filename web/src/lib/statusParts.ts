import type { CameraApi } from '@/lib/api'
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
