import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'

// Focus mode changes shared by the Focus card's buttons and the f key.

/** Puts the camera into auto focus. */
export const focusAuto = (cmd: Command, api: CameraApi) =>
  cmd.run(() => api.setFocusMode('auto'), { refresh: ['focus'] })

/**
 * Switches to manual focus, holding focus where it is now: reads the
 * position, switches to manual and sets that position back. Returns the
 * position, or undefined if a step failed.
 */
export const focusManual = (cmd: Command, api: CameraApi) =>
  cmd.run(
    async () => {
      const { position } = await api.getFocus()
      await api.setFocusMode('manual')
      await api.setFocus(position)
      return position
    },
    { refresh: ['focus'] },
  )

/**
 * The f key: auto focus if the camera is in manual, otherwise manual holding
 * focus where it is. Reads the mode from the camera, not the page's status,
 * which may be stale or not polled at all.
 */
export const focusToggle = (cmd: Command, api: CameraApi) =>
  cmd.run(
    async () => {
      const { mode, position } = await api.getFocus()
      if (mode === 'manual') return api.setFocusMode('auto')
      await api.setFocusMode('manual')
      await api.setFocus(position)
    },
    { refresh: ['focus'] },
  )
