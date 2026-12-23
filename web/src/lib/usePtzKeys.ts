import { watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { useHold } from '@/lib/useHold'
import { focusToggle } from '@/lib/focusMode'
import { cycleExposure, cycleWhiteBalance } from '@/lib/imageModes'
import { focusSpeed, panSpeed, tiltSpeed, zoomSpeed } from '@/lib/ptzSpeed'
import { cyclePlusMinus, isStepped, plusMinusTarget, settingStepped, type SteppedTarget } from '@/lib/plusMinus'
import type { Direction } from '@/types'

const panKeys: Record<string, Direction> = { ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' }
// '+' and '_' are '=' and '-' with Shift held. '=' is up (zoom in, focus
// far, iris open, shutter faster); '-' is down.
const plusMinusKeys: Record<string, 'up' | 'down'> = { '=': 'up', '+': 'up', '-': 'down', _: 'down' }
// f toggles auto / manual focus; e and w step to the next exposure / white
// balance mode. Lower case only, so F, E and W (Shift or Caps Lock) are free.
// Page Down / Page Up step the -/+ target forward / back; Home picks Zoom.
const targetKeys: Record<string, 1 | -1 | 'home'> = { PageDown: 1, PageUp: -1, Home: 'home' }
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
 * Keyboard control for a page's camera: hold an arrow key to pan/tilt; release
 * to stop. = (or +) and - (or _) drive what plusMinusTarget picks: hold to zoom
 * or focus (in/far, out/near), or press to step a setting (iris, shutter, gain, bright, expcomp, rgain, bgain) up/down
 * (holding repeats the step). One move at a time.
 * f toggles focus between auto and manual (manual holds focus where it is);
 * e and w step through the exposure and white balance modes; Page Down
 * (Page Up) moves the -/+ target to the next (previous) choice, Home to Zoom.
 * Works anywhere on the page, including on a focused tab (whose own arrow-key
 * navigation it takes over). Keys with Ctrl, Alt or Meta are left to the
 * browser. If slug changes while a key is held,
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

  // Steps one setting; a refused step (wrong exposure mode) shows as the
  // command error. The Settings list, if open, re-reads the value.
  let stepping = false
  async function stepSetting(cam: CameraApi, name: SteppedTarget, dir: 'up' | 'down') {
    if (stepping) return // key repeat is faster than the camera; drop extras
    stepping = true
    try {
      await cmd.run(() => cam.stepSetting(name, dir), { refresh: false })
      settingStepped.emit({ api: cam, name })
    } finally {
      stepping = false
    }
  }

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
      const dir = plusMinusKeys[e.key]
      const modeKey = modeKeys[e.key]
      // Page Down / Page Up pick the next / previous -/+ target and Home goes
      // back to Zoom, in place of scrolling. Only a page choice, not a camera
      // command, so Protect? doesn't block it; a held move stops.
      const pick = targetKeys[e.key]
      if (pick) {
        if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || ignored(e)) return
        e.preventDefault()
        e.stopPropagation()
        if (e.repeat) return
        if (pick === 'home') plusMinusTarget.value = 'zoom'
        else cyclePlusMinus(pick)
        return
      }
      if ((!pan && !dir && !modeKey) || e.ctrlKey || e.metaKey || e.altKey || ignored(e)) return
      e.preventDefault()
      e.stopPropagation() // e.g. a focused tab would move to the next tab
      if (blocked()) return
      const target = plusMinusTarget.value
      if (dir && isStepped(target)) {
        // A step per press; key repeat steps again. Not while a move is held.
        if (hold.isActive() || !slug.value) return
        void stepSetting(api.value, target, dir)
        return
      }
      if (e.repeat) return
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
      else if (target === 'focus')
        press(
          e.key,
          (cam) => cam.focusDrive(dir === 'up' ? 'far' : 'near', focusSpeed.value),
          (cam) => cmd.run(() => cam.focusStop(), { refresh: ['focus'] }),
        )
      else
        press(
          e.key,
          (cam) => cam.zoomDrive(dir === 'up' ? 'tele' : 'wide', zoomSpeed.value),
          (cam) => cmd.run(() => cam.zoomStop(), { refresh: ['zoom'] }),
        )
    },
    { capture: true },
  )
  // The keys are ignored while a select has focus, so a select gives it up
  // once a choice is made (exposure mode, white balance, -/+ target, rates…):
  // the keys work straight away, without clicking the page.
  useEventListener(
    window,
    'change',
    (e: Event) => {
      if (e.target instanceof HTMLSelectElement) e.target.blur()
    },
    { capture: true },
  )
  useEventListener(window, 'keyup', (e: KeyboardEvent) => {
    // Shift may be released first, turning '+' back into '=': match either.
    const same = e.key === heldKey || (plusMinusKeys[e.key] && plusMinusKeys[e.key] === plusMinusKeys[heldKey])
    if (same && heldKey) {
      heldKey = ''
      hold.release()
    }
  })

  // Switching camera stops a held move (on the camera it was moving), and so
  // does the camera becoming protected mid-move.
  watch(slug, () => hold.release())
  watch(plusMinusTarget, () => {
    heldKey = ''
    hold.release()
  })
  watch(blocked, (b) => {
    if (b) {
      heldKey = ''
      hold.release()
    }
  })
}
