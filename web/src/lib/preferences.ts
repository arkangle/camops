import { ref, watch } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { getPreferences, patchPreferences, setPreference } from '@/lib/api'
import { focusSpeed, panSpeed, tiltSpeed, zoomSpeed } from '@/lib/ptzSpeed'
import type { PreferenceName, Preferences, PreferencesBody, PresetCount } from '@/types'

// camops-wide preferences, saved in the database (one row each; /preferences) and
// shared by every browser. The values live in plain refs (the speeds in
// ptzSpeed.ts, presetCount here) so controls and keys on any page read them
// directly; usePreferencesSync fills them from the server.

export const preferencesKey = ['preferences'] as const

export const presetCounts: readonly PresetCount[] = [9, 12, 16]
/** How many preset buttons the preset grids show. */
export const presetCount = ref<PresetCount>(16)
/** Columns for a preset grid, so rows and columns stay close: 3×3, 4×3, 4×4. */
export const presetColumns = (n: PresetCount) => (n === 9 ? 3 : 4)
/**
 * The quick preset buttons in grid order. With 9 they sit like a keypad
 * (7 8 9 / 4 5 6 / 1 2 3), matching the keypad keys; otherwise 1..N in rows.
 */
export const presetOrder = (n: PresetCount) =>
  n === 9 ? [7, 8, 9, 4, 5, 6, 1, 2, 3] : Array.from({ length: n }, (_, i) => i + 1)

function apply(p: Preferences) {
  panSpeed.value = p.pan_speed
  tiltSpeed.value = p.tilt_speed
  zoomSpeed.value = p.zoom_speed
  focusSpeed.value = p.focus_speed
  presetCount.value = p.preset_count
}

/** Loads the saved preferences into the shared refs. Call once, in App. */
export function usePreferencesSync() {
  const q = useQuery({ queryKey: preferencesKey, queryFn: getPreferences, staleTime: 60_000 })
  watch(
    () => q.data.value,
    (p) => p && apply(p),
    { immediate: true },
  )
  return q
}

/** Every preference's current value, from the shared refs. */
export function currentPreferences(): PreferencesBody {
  return {
    pan_speed: panSpeed.value,
    tilt_speed: tiltSpeed.value,
    zoom_speed: zoomSpeed.value,
    focus_speed: focusSpeed.value,
    preset_count: presetCount.value,
  }
}

/**
 * Saves preferences by name, taking their values from the shared refs: one
 * name is a PUT of that setting alone, several are one PATCH. The cache is
 * updated from the reply.
 */
export function useSavePreferences() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (names: PreferenceName[]) => {
      const now = currentPreferences()
      if (names.length === 1) {
        const p = await setPreference(names[0]!, now[names[0]!])
        queryClient.setQueryData<Preferences>(preferencesKey, (old) =>
          old ? { ...old, [p.name]: p.value, updated_at: p.updated_at } : old,
        )
      } else {
        const patch = Object.fromEntries(names.map((n) => [n, now[n]])) as Partial<PreferencesBody>
        queryClient.setQueryData(preferencesKey, await patchPreferences(patch))
      }
    },
  })
}
