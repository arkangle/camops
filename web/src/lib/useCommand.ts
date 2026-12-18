import { ref, type Ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { ApiError } from '@arkangle/govue-web'
import type { CameraApi } from '@/lib/api'
import { partFields, readPart, type StatusPart } from '@/lib/statusParts'
import type { Status } from '@/types'

export const statusKey = (slug: string) => ['status', slug] as const

/**
 * What to re-read after a command: 'full' re-reads GET /status (9 camera
 * inquiries), a list re-reads only those parts through their own endpoints,
 * false reads nothing.
 */
export type Refresh = 'full' | false | StatusPart[]

/**
 * Runs camera commands for one view: tracks the last error and how many are
 * in flight, and refreshes the live status after each one.
 */
export function useCommand(slug: Ref<string>, api: Ref<CameraApi>) {
  const queryClient = useQueryClient()
  const error = ref<unknown>(null)
  const busy = ref(0)

  // What commands have asked to re-read and that hasn't started yet. Commands
  // finishing while a read is pending share it.
  let wantFull = false
  const wantParts = new Set<StatusPart>()
  let queued = false

  function request(refresh: Refresh) {
    if (refresh === false) return
    if (refresh === 'full') wantFull = true
    else refresh.forEach((p) => wantParts.add(p))
    if (!queued) void flush()
  }

  async function flush() {
    queued = true
    const filters = { queryKey: statusKey(slug.value) }
    // A status read already in flight started before the command: let it finish
    // (rather than abort it) so it can't overwrite what is read next.
    while (queryClient.isFetching(filters) > 0) {
      await queryClient.refetchQueries(filters, { cancelRefetch: false })
    }
    const full = wantFull
    const parts = [...wantParts]
    wantFull = false
    wantParts.clear()
    queued = false

    if (full) {
      // A full read covers every part.
      await queryClient.refetchQueries(filters, { cancelRefetch: false })
    } else if (parts.length) {
      await readParts(parts)
    }
  }

  async function readParts(parts: StatusPart[]) {
    const camApi = api.value
    const key = statusKey(slug.value)
    const results = await Promise.allSettled(parts.map((p) => readPart(camApi, p)))
    queryClient.setQueryData<Status>(key, (old) => {
      if (!old) return old // no status yet: the first full read will fill it
      const next: Status = { ...old }
      const unavailable = { ...old.unavailable }
      results.forEach((r, i) => {
        const { fields, key: name } = partFields[parts[i]!]
        if (r.status === 'fulfilled') {
          Object.assign(next, r.value)
          delete unavailable[name]
        } else if (r.reason instanceof ApiError && r.reason.status === 409) {
          // The camera refused the inquiry, as /status reports it.
          for (const f of fields) (next as unknown as Record<string, unknown>)[f] = null
          unavailable[name] = r.reason.message
        }
        // Any other failure (timeout, network) keeps the last known values.
      })
      next.unavailable = Object.keys(unavailable).length ? unavailable : undefined
      return next
    })
  }

  async function run<T>(fn: () => Promise<T>, opts: { refresh?: Refresh } = {}): Promise<T | undefined> {
    busy.value++
    error.value = null
    try {
      return await fn()
    } catch (err) {
      error.value = err
      return undefined
    } finally {
      busy.value--
      request(opts.refresh ?? 'full')
    }
  }

  return { run, error, busy, clearError: () => (error.value = null) }
}

export type Command = ReturnType<typeof useCommand>
