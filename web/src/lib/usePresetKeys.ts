import { onScopeDispose, ref, watch, type Ref } from 'vue'
import { useEventBus, useEventListener } from '@vueuse/core'
import { useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import type { CameraApi } from '@/lib/api'
import { presetsKey, type Command } from '@/lib/useCommand'
import { LONG_PRESS_MS, LONG_PRESS_SHOW_MS } from '@/lib/useLongPress'
import { confirmChanges } from '@/lib/confirmSetting'
import { ignored } from '@/lib/usePtzKeys'

/** Keypad 1–9 by physical key (not the top-row digits); only with Num Lock on. */
const numpadKey = /^Numpad([1-9])$/

/** The preset whose keypad key is held long enough to show hold feedback. */
export const presetKeyHeld = ref<{ slug: string; n: number } | null>(null)
/** A keypad key recalled or stored a preset, so a presets panel can mark it. */
export const presetUsed = useEventBus<{ slug: string; n: number; action: 'recall' | 'store' }>('camops.presetUsed')

/** What a keypad press does: recall (tap) or store (hold) preset n on camera slug. */
export type PresetActions = {
  recall: (slug: string, n: number) => unknown
  store: (slug: string, n: number) => unknown
}

/**
 * The Camera page's preset actions, as its presets panel does them: recall
 * refreshes position, zoom and focus; store asks first when Confirm? is ticked.
 */
export function cameraPresetActions(api: Ref<CameraApi>, cmd: Command): PresetActions {
  const queryClient = useQueryClient()
  return {
    async recall(s, n) {
      const cam = api.value
      presetUsed.emit({ slug: s, n, action: 'recall' })
      await cmd.run(() => cam.presetRecall(n), { refresh: ['pantilt', 'zoom', 'focus'] })
      queryClient.invalidateQueries({ queryKey: presetsKey(s) })
    },
    async store(s, n) {
      const cam = api.value
      const ok =
        !confirmChanges.value ||
        (await confirm({
          title: `Store Preset ${n}?`,
          description: "Saves the camera's current position, zoom and focus, replacing what preset " + n + ' held.',
          confirmLabel: 'Store',
        }))
      if (!ok) return
      presetUsed.emit({ slug: s, n, action: 'store' })
      await cmd.run(() => cam.presetStore(n), { refresh: false })
      queryClient.invalidateQueries({ queryKey: presetsKey(s) })
    },
  }
}

/**
 * Keypad 1–9 on the page's camera (slug): a tap runs actions.recall, holding
 * LONG_PRESS_MS runs actions.store instead. Only with Num Lock on; not with
 * Shift, Ctrl, Alt or Meta, nor while typing.
 */
export function usePresetKeys(slug: Ref<string>, actions: PresetActions) {
  let held: { code: string; slug: string; n: number } | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  let showTimer: ReturnType<typeof setTimeout> | undefined

  function cancel() {
    clearTimeout(timer)
    clearTimeout(showTimer)
    held = null
    presetKeyHeld.value = null
  }

  useEventListener(
    window,
    'keydown',
    (e: KeyboardEvent) => {
      const m = numpadKey.exec(e.code)
      // Num Lock off leaves the keypad as arrows, Home, End… (2/4/6/8 pan).
      if (!m || !e.getModifierState('NumLock')) return
      if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || ignored(e)) return
      e.preventDefault()
      e.stopPropagation()
      if (e.repeat || held || !slug.value) return
      const h = { code: e.code, slug: slug.value, n: Number(m[1]) }
      held = h
      showTimer = setTimeout(() => (presetKeyHeld.value = { slug: h.slug, n: h.n }), LONG_PRESS_SHOW_MS)
      timer = setTimeout(() => {
        cancel()
        void actions.store(h.slug, h.n)
      }, LONG_PRESS_MS)
    },
    { capture: true },
  )
  useEventListener(window, 'keyup', (e: KeyboardEvent) => {
    if (!held || e.code !== held.code) return
    const h = held
    cancel()
    void actions.recall(h.slug, h.n)
  })
  // A key released while the window is in the background never sends keyup.
  useEventListener(window, 'blur', cancel)
  watch(slug, cancel)
  onScopeDispose(cancel)
}
