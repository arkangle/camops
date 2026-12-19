import { computed, inject, provide, ref, toValue, type InjectionKey, type MaybeRefOrGetter, type Ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useDocumentVisibility } from '@vueuse/core'
import { getAtem } from '@/lib/api'
import { atemRate } from '@/lib/statusRate'
import type { AtemState } from '@/types'

/** The query key of a switcher's state; ['atem'] matches every switcher. */
export const atemKey = (id?: number) => (id === undefined ? (['atem'] as const) : (['atem', id] as const))

/**
 * A switcher's program and preview. The server keeps a session with each
 * switcher and answers from memory, so polling is cheap. It polls at the
 * chosen rate (atemRate; Off stops it), and every 100ms while a transition
 * runs so Auto's progress shows. An id of 0 means no switcher: nothing is
 * fetched. Callers on the same switcher share one query.
 */
export function useAtem(id: MaybeRefOrGetter<number>) {
  const visible = useDocumentVisibility()
  // Options as a computed, so changing the rate or visibility reschedules the
  // poll at once (a stopped interval wouldn't otherwise restart).
  return useQuery(
    computed(() => {
      const rate = visible.value === 'visible' ? atemRate.value : 0
      const sid = toValue(id)
      return {
        queryKey: atemKey(sid),
        queryFn: () => getAtem(sid),
        enabled: sid > 0,
        refetchInterval: (q: { state: { data?: AtemState } }) => {
          if (q.state.data?.in_transition) return 100
          return rate > 0 ? rate : false
        },
      }
    }),
  )
}

// The switcher a page (a broadcast) uses, for the tally badges inside it.
const switcherKey: InjectionKey<Ref<number>> = Symbol('atem-switcher')

/** Makes id the switcher that tally badges below this component follow. */
export function provideSwitcher(id: Ref<number>) {
  provide(switcherKey, id)
}

export type Tally = 'program' | 'preview' | null

/**
 * Whether the camera is on program or preview on the page's switcher (see
 * provideSwitcher), by its input there. Null where no switcher is provided.
 */
export function useTally(slug: Ref<string>) {
  const atem = useAtem(inject(switcherKey, ref(0)))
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

/**
 * Runs a command on switcher id, puts the returned state in the cache, and
 * keeps the last error.
 */
export function useAtemCommand(id: MaybeRefOrGetter<number>) {
  const queryClient = useQueryClient()
  const busy = ref(false)
  const error = ref<unknown>(null)
  async function run(fn: (id: number) => Promise<AtemState>) {
    const sid = toValue(id)
    busy.value = true
    error.value = null
    try {
      queryClient.setQueryData(atemKey(sid), await fn(sid))
    } catch (err) {
      error.value = err
      queryClient.invalidateQueries({ queryKey: atemKey(sid) })
    } finally {
      busy.value = false
    }
  }
  return { run, busy, error, clearError: () => (error.value = null) }
}
