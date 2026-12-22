import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { aeModes, wbModes } from '@/types'

// Exposure and white balance mode changes for the e and w keys.

const next = <T>(list: readonly T[], cur: T) => list[(list.indexOf(cur) + 1) % list.length]!

/**
 * The e key: the next exposure mode, wrapping. Reads the mode from the camera
 * first, as the page's status may be stale or not polled.
 */
export const cycleExposure = (cmd: Command, api: CameraApi) =>
  cmd.run(
    async () => {
      const mode = next(aeModes, (await api.getExposureMode()).mode)
      await api.setExposureMode(mode)
      return mode
    },
    { refresh: ['ae'] },
  )

/** The w key: the next white balance mode, wrapping; read from the camera first. */
export const cycleWhiteBalance = (cmd: Command, api: CameraApi) =>
  cmd.run(
    async () => {
      const mode = next(wbModes, (await api.getWBMode()).mode)
      await api.setWBMode(mode)
      return mode
    },
    { refresh: ['wb'] },
  )
