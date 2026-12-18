import { onBeforeUnmount } from 'vue'
import { useEventListener } from '@vueuse/core'

/**
 * Press-and-hold control: start() on press, stop() once on release, however
 * the press ends (pointer up, leaving the button, cancel, window blur, unmount).
 * The stop waits for the start to have been sent, so the camera never keeps
 * moving because the two requests raced.
 */
export function useHold(stop: () => Promise<unknown>) {
  let active: Promise<unknown> | null = null

  function press(start: () => Promise<unknown>) {
    if (active) return
    active = start().catch(() => undefined)
  }

  async function release() {
    const started = active
    if (!started) return
    active = null
    await started
    await stop()
  }

  useEventListener(window, 'blur', release)
  useEventListener(document, 'visibilitychange', () => document.hidden && release())
  onBeforeUnmount(release)

  /** Pointer handlers to spread on the button: v-bind="handlers(() => api.move(...))". */
  function handlers(start: () => Promise<unknown>) {
    return {
      onPointerdown: (e: PointerEvent) => {
        if (e.button !== 0) return
        ;(e.currentTarget as Element).setPointerCapture?.(e.pointerId)
        press(start)
      },
      onPointerup: release,
      onPointercancel: release,
      onLostpointercapture: release,
      onContextmenu: (e: Event) => e.preventDefault(),
    }
  }

  return { press, release, handlers, isActive: () => active !== null }
}
