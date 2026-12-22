import { computed, type Ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useDocumentVisibility } from '@vueuse/core'
import { cameraApi } from '@/lib/api'
import { presetsKey, ptzfKey } from '@/lib/useCommand'
import { ptzfParts, readStatusParts } from '@/lib/statusParts'
import { statusRate } from '@/lib/statusRate'

/**
 * A camera's pan/tilt/zoom/focus and exposure / white balance modes, polled at
 * the shared rate while the page is visible: 5 small reads instead of the
 * 9-inquiry /status. Every caller with the same slug shares one query.
 */
export function usePtzf(slug: Ref<string>) {
  const visible = useDocumentVisibility()
  return useQuery({
    queryKey: computed(() => ptzfKey(slug.value)),
    queryFn: () => readStatusParts(cameraApi(slug.value), ptzfParts),
    enabled: computed(() => !!slug.value),
    refetchInterval: computed(() =>
      visible.value === 'visible' && statusRate.value > 0 ? statusRate.value : false,
    ),
  })
}

/** Presets camops has recorded as set on a camera. */
export function usePresets(slug: Ref<string>) {
  return useQuery({
    queryKey: computed(() => presetsKey(slug.value)),
    queryFn: () => cameraApi(slug.value).listPresets(),
    enabled: computed(() => !!slug.value),
  })
}
