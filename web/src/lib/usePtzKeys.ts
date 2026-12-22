import { watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { useHold } from '@/lib/useHold'
import { focusToggle } from '@/lib/focusMode'
import { cycleExposure, cycleWhiteBalance } from '@/lib/imageModes'
import { panSpeed, tiltSpeed, zoomSpeed } from '@/lib/ptzSpeed'
import type { Direction } from '@/types'

const panKeys: Record<string, Direction> = { ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' }
// '+' and '_' are '=' and '-' with Shift held.
const zoomKeys: Record<string, 'tele' | 'wide'> = { '=': 'tele', '+': 'tele', '-': 'wide', _: 'wide' }
// f toggles auto / manual focus; e and w step to the next exposure / white
// balance mode. Lower case only, so F, E and W (Shift or Caps Lock) are free.
const modeKeys: Record<string, (cmd: Command, api: CameraApi) => Promise<unknown>> = {
  f: focusToggle,
  e: cycleExposure,
  w: cycleWhiteBalance,
}

// Keys are left alone while typing in a field, on a slider, or in a dialog.
export const ignored = (e: KeyboardEvent) =>
  (e.target as HTMLElement | null)?.closest('input, textarea, select, [contenteditable], [role="slider"], [role="dialog"]') !=
  null

/**
 * Keyboard control for a page's camera: hold an arrow key to pan/tilt, = (or
 * +) to zoom in, - (or _) to zoom out; release to stop. One move at a time.
 * f toggles focus between auto and manual (manual holds focus where it is);
 * e and w step through the exposure and white balance modes.
 * Works anywhere on the page, including on a focused tab (whose own arrow-key
 * navigation it takes over). Keys with Ctrl, Alt or Meta are left to the
 * browser (Ctrl+- still zooms the page). If slug changes while a key is held,
 * the move stops on the camera it started on.
 */
export function usePtzKeys(
  slug: Ref<string>,
  api: Ref<CameraApi>,
  cmd: Command,
  /** When true (Protect? on the live camera), the keys are swallowed and nothing is sent. */
  blocked: () => boolean = () => false,
) {
  // Each press queues the stop for its own camera and kind; useHold calls
  // stop once per press, in order, so a new press can't steal an old stop.
  const stops: (() => Promise<unknown>)[] = []
  const hold = useHold(() => stops.shift()?.() ?? Promise.resolve())
  let heldKey = ''

  function press(key: string, start: (cam: CameraApi) => Promise<unknown>, stop: (cam: CameraApi) => Promise<unknown>) {
    if (hold.isActive() || !slug.value) return
    const cam = api.value
    heldKey = key
    stops.push(() => stop(cam))
    hold.press(() => cmd.run(() => start(cam), { refresh: false }))
  }

  useEventListener(
    window,
    'keydown',
    (e: KeyboardEvent) => {
      const pan = panKeys[e.key]
      const zoom = zoomKeys[e.key]
      const modeKey = modeKeys[e.key]
      if ((!pan && !zoom && !modeKey) || e.ctrlKey || e.metaKey || e.altKey || ignored(e)) return
      e.preventDefault()
      e.stopPropagation() // e.g. a focused tab would move to the next tab
      if (e.repeat || blocked()) return
      if (modeKey) {
        // One command per press; not while a move is held.
        if (hold.isActive() || !slug.value) return
        void modeKey(cmd, api.value)
      } else if (pan)
        press(
          e.key,
          (cam) => cam.panTiltMove(pan, panSpeed.value, tiltSpeed.value),
          (cam) => cmd.run(() => cam.panTiltStop(), { refresh: ['pantilt'] }),
        )
      else
        press(
          e.key,
          (cam) => cam.zoomDrive(zoom!, zoomSpeed.value),
          (cam) => cmd.run(() => cam.zoomStop(), { refresh: ['zoom'] }),
        )
    },
    { capture: true },
  )
  useEventListener(window, 'keyup', (e: KeyboardEvent) => {
    // Shift may be released first, turning '+' back into '=': match either.
    const same = e.key === heldKey || (zoomKeys[e.key] && zoomKeys[e.key] === zoomKeys[heldKey])
    if (same && heldKey) {
      heldKey = ''
      hold.release()
    }
  })

  // Switching camera stops a held move (on the camera it was moving), and so
  // does the camera becoming protected mid-move.
  watch(slug, () => hold.release())
  watch(blocked, (b) => {
    if (b) {
      heldKey = ''
      hold.release()
    }
  })
}
