import { computed, type MaybeRefOrGetter } from 'vue'
import { protectLive } from '@/lib/confirmSetting'
import { useAtem } from '@/lib/useAtem'

/**
 * Protect? on a broadcast: which camera is live on its switcher. guarding is
 * Protect? ticked with the switcher connected; isLive(slug) is that camera's
 * input being on program. An id of 0 (no switcher) never guards.
 */
export function useLiveGuard(switcherId: MaybeRefOrGetter<number>) {
  const atem = useAtem(switcherId)
  const guarding = computed(() => protectLive.value && !!atem.data.value?.connected)
  function isLive(slug: string) {
    const d = atem.data.value
    if (!d?.connected) return false
    const input = d.inputs.find((i) => i.camera === slug)
    return !!input && input.number === d.program
  }
  return { atem, guarding, isLive }
}
