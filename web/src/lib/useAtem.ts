import { computed, ref, type Ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useDocumentVisibility } from '@vueuse/core'
import { getAtem } from '@/lib/api'
import { atemRate } from '@/lib/statusRate'
import type { AtemState } from '@/types'

export const atemKey = ['atem'] as const

/**
 * The switcher's program and preview. The server keeps a session with the
 * switcher and answers from memory, so polling is cheap. It polls at the
 * chosen rate (atemRate; Off stops it), every 100ms while a transition runs so
 * Auto's progress shows, and no faster than 10s when no switcher is set up.
 * Every caller shares one query.
 */
export function useAtem() {
  const visible = useDocumentVisibility()
  // Options as a computed, so changing the rate or visibility reschedules the
  // poll at once (a stopped interval wouldn't otherwise restart).
  return useQuery(
    computed(() => {
      const rate = visible.value === 'visible' ? atemRate.value : 0
      return {
        queryKey: atemKey,
        queryFn: getAtem,
        refetchInterval: (q: { state: { data?: AtemState } }) => {
          const d = q.state.data
          if (d?.in_transition) return 100
          if (rate <= 0) return false
          return d && !d.configured ? Math.max(rate, 10_000) : rate
        },
      }
    }),
  )
}

export type Tally = 'program' | 'preview' | null

/** Whether the camera is on program or preview, by its ATEM input. */
export function useTally(slug: Ref<string>) {
  const atem = useAtem()
  return computed<Tally>(() => {
    const d = atem.data.value
    if (!d?.connected) return null
    const input = d.inputs.find((i) => i.camera === slug.value)
    if (!input) return null
    if (input.number === d.program) return 'program'
    if (input.number === d.preview) return 'preview'
    return null
  })
}

/** Runs a switcher command, puts the returned state in the cache, and keeps the last error. */
export function useAtemCommand() {
  const queryClient = useQueryClient()
  const busy = ref(false)
  const error = ref<unknown>(null)
  async function run(fn: () => Promise<AtemState>) {
    busy.value = true
    error.value = null
    try {
      queryClient.setQueryData(atemKey, await fn())
    } catch (err) {
      error.value = err
      queryClient.invalidateQueries({ queryKey: atemKey })
    } finally {
      busy.value = false
    }
  }
  return { run, busy, error, clearError: () => (error.value = null) }
}
