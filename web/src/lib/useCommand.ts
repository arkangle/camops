import { ref, type Ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'

export const statusKey = (slug: string) => ['status', slug] as const

/**
 * Runs camera commands for one view: tracks the last error and how many are
 * in flight, and refreshes the live status after each one.
 */
export function useCommand(slug: Ref<string>) {
  const queryClient = useQueryClient()
  const error = ref<unknown>(null)
  const busy = ref(0)

  // After a command, read status once more. A read already in flight started
  // before the command, so let it finish (not abort it, as invalidation would)
  // and then read again; commands finishing meanwhile share that one read.
  let queued = false
  async function refreshStatus() {
    if (queued) return
    queued = true
    const filters = { queryKey: statusKey(slug.value) }
    while (queryClient.isFetching(filters) > 0) {
      await queryClient.refetchQueries(filters, { cancelRefetch: false })
    }
    queued = false
    await queryClient.refetchQueries(filters, { cancelRefetch: false })
  }

  async function run<T>(fn: () => Promise<T>, opts: { refresh?: boolean } = {}): Promise<T | undefined> {
    busy.value++
    error.value = null
    try {
      return await fn()
    } catch (err) {
      error.value = err
      return undefined
    } finally {
      busy.value--
      if (opts.refresh !== false) refreshStatus()
    }
  }

  return { run, error, busy, clearError: () => (error.value = null) }
}

export type Command = ReturnType<typeof useCommand>
