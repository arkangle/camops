import { ref, type Ref } from 'vue'
import { useQueryClient, type QueryFilters } from '@tanstack/vue-query'
import type { CameraApi } from '@/lib/api'
import { emptyStatus, mergeParts, mergeTileStatus, readPart, type StatusPart } from '@/lib/statusParts'
import type { Status } from '@/types'

/** Full live status of a camera (GET /status), as the camera page polls it. */
export const statusKey = (slug: string) => ['status', slug] as const
/** Pan/tilt/zoom/focus and AE/WB modes, as a broadcast tile polls it. Same Status shape. */
export const ptzfKey = (slug: string) => ['ptzf', slug] as const
/** Presets camops has recorded for a camera. */
export const presetsKey = (slug: string) => ['presets', slug] as const

/** Every cached live-status query of one camera (both of the above). */
const liveFilters = (slug: string): QueryFilters => ({
  predicate: (q) => q.queryKey[1] === slug && (q.queryKey[0] === 'status' || q.queryKey[0] === 'ptzf'),
})

/**
 * What to re-read after a command: 'full' re-reads the live-status queries
 * (GET /status is 9 camera inquiries), a list re-reads only those parts
 * through their own endpoints, false reads nothing.
 */
export type Refresh = 'full' | false | StatusPart[]

/**
 * Refreshes cameras' live status after commands. Commands on one camera that
 * finish close together share one read; a read already in flight finishes
 * first (it started before the command, so must not overwrite what's read next).
 */
export function useLiveRefresh() {
  const queryClient = useQueryClient()
  const pending = new Map<string, { full: boolean; parts: Set<StatusPart>; queued: boolean }>()

  function request(slug: string, api: CameraApi, refresh: Refresh) {
    if (refresh === false) return
    let p = pending.get(slug)
    if (!p) pending.set(slug, (p = { full: false, parts: new Set(), queued: false }))
    if (refresh === 'full') p.full = true
    else refresh.forEach((part) => p.parts.add(part))
    if (!p.queued) void flush(slug, api, p)
  }

  async function flush(slug: string, api: CameraApi, p: { full: boolean; parts: Set<StatusPart>; queued: boolean }) {
    p.queued = true
    const filters = liveFilters(slug)
    while (queryClient.isFetching(filters) > 0) {
      await queryClient.refetchQueries({ ...filters, type: 'active' }, { cancelRefetch: false })
    }
    const full = p.full
    const parts = [...p.parts]
    p.full = false
    p.parts.clear()
    p.queued = false

    if (full) {
      await queryClient.refetchQueries({ ...filters, type: 'active' }, { cancelRefetch: false })
    } else if (parts.length) {
      const results = await Promise.allSettled(parts.map((part) => readPart(api, part)))
      queryClient.setQueriesData<Status>(filters, (old) => (old ? mergeParts(old, parts, results) : old))
    }
  }

  /**
   * Puts tile state the server already read (a button recall's result) into
   * the camera's live-status caches, in place of re-reading it. Waits for a
   * read already in flight, which started earlier and would overwrite it.
   */
  async function apply(slug: string, st: Status) {
    const filters = liveFilters(slug)
    while (queryClient.isFetching(filters) > 0) {
      await queryClient.refetchQueries({ ...filters, type: 'active' }, { cancelRefetch: false })
    }
    queryClient.setQueriesData<Status>(filters, (old) => mergeTileStatus(old ?? emptyStatus, st))
  }

  return { request, apply }
}

/**
 * Runs camera commands for one (possibly changing) camera: tracks the last
 * error and how many are in flight, and refreshes the live status after each.
 */
export function useCommand(slug: Ref<string>, api: Ref<CameraApi>) {
  const live = useLiveRefresh()
  const error = ref<unknown>(null)
  const busy = ref(0)

  async function run<T>(fn: () => Promise<T>, opts: { refresh?: Refresh } = {}): Promise<T | undefined> {
    // Bind the camera now: the active camera may change before the command ends.
    const cam = slug.value
    const camApi = api.value
    busy.value++
    error.value = null
    try {
      return await fn()
    } catch (err) {
      error.value = err
      return undefined
    } finally {
      busy.value--
      live.request(cam, camApi, opts.refresh ?? 'full')
    }
  }

  return { run, error, busy, clearError: () => (error.value = null), slug, api }
}

export type Command = ReturnType<typeof useCommand>
