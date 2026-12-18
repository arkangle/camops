import { onBeforeUnmount, ref } from 'vue'

/** How long a press must last to count as a long press. */
export const LONG_PRESS_MS = 2000
/** Feedback starts only after this, so ordinary clicks don't flash. */
export const LONG_PRESS_SHOW_MS = 250

/**
 * Click-or-hold buttons: a click runs `short`, holding LONG_PRESS_MS runs
 * `long` instead (and swallows the click that follows). `holding` is the key
 * of the button showing hold feedback, for <HoldFill>.
 */
export function useLongPress<K>() {
  const holding = ref<K | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined
  let showTimer: ReturnType<typeof setTimeout> | undefined
  let swallowClick = false

  function cancel() {
    clearTimeout(timer)
    clearTimeout(showTimer)
    holding.value = null
  }

  onBeforeUnmount(cancel)

  /** Event handlers to spread on a button: v-bind="press.bind(key, { short, long })". */
  function bind(key: K, actions: { short: () => unknown; long: () => unknown }) {
    return {
      onPointerdown: (e: PointerEvent) => {
        swallowClick = false // a finished hold released off the button leaves no click to swallow
        if (e.button !== 0) return
        cancel()
        showTimer = setTimeout(() => (holding.value = key as never), LONG_PRESS_SHOW_MS)
        timer = setTimeout(() => {
          holding.value = null
          swallowClick = true
          actions.long()
        }, LONG_PRESS_MS)
      },
      onPointerup: cancel,
      onPointerleave: cancel,
      onPointercancel: cancel,
      onContextmenu: (e: Event) => e.preventDefault(),
      onClick: () => {
        if (swallowClick) {
          swallowClick = false
          return
        }
        actions.short()
      },
    }
  }

  return { holding, bind, cancel }
}
