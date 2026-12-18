<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { onKeyStroke } from '@vueuse/core'
import { ChevronDown, ChevronUp, RefreshCw } from '@lucide/vue'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Button } from '@arkangle/govue-web/ui/button'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import CameraTile from '@/components/CameraTile.vue'
import PanTiltPanel from '@/components/PanTiltPanel.vue'
import ZoomFocusPanel from '@/components/ZoomFocusPanel.vue'
import ShotButtons from '@/components/ShotButtons.vue'
import { cameraApi, getBroadcast } from '@/lib/api'
import { presetsKey, useCommand } from '@/lib/useCommand'
import { usePtzf } from '@/lib/usePtzf'
import { statusRate, statusRates } from '@/lib/statusRate'

const props = defineProps<{ id: number }>()
const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()

const broadcast = useQuery({
  queryKey: computed(() => ['broadcast', props.id]),
  queryFn: () => getBroadcast(props.id),
})
const cameras = computed(() => broadcast.data.value?.cameras ?? [])

// The camera the shared controls drive. Kept locally (so a switch takes effect
// at once) and mirrored to ?cam= so a reload keeps it.
const active = ref(typeof route.query.cam === 'string' ? route.query.cam : '')
watch(
  cameras,
  (list) => {
    if (list.length && !list.some((c) => c.slug === active.value)) active.value = list[0]!.slug
  },
  { immediate: true },
)
watch(active, (slug) => {
  if (slug && route.query.cam !== slug) router.replace({ query: { ...route.query, cam: slug } })
})

const activeCamera = computed(() => cameras.value.find((c) => c.slug === active.value))
const api = computed(() => cameraApi(active.value))
const cmd = useCommand(active, api)
// Camera tiles and the shared controls start hidden; while hidden they're not
// mounted, so nothing polls the cameras.
const showCameras = ref(false)
const status = usePtzf(computed(() => (showCameras.value ? active.value : '')))

// Keys 1–9 pick a camera, unless typing.
const digits = ['1', '2', '3', '4', '5', '6', '7', '8', '9']
onKeyStroke(digits, (e) => {
  if (!showCameras.value) return
  if ((e.target as HTMLElement | null)?.closest('input, textarea, select, [role="dialog"]')) return
  const cam = cameras.value[Number(e.key) - 1]
  if (cam) active.value = cam.slug
})

// A tile's preset chip: make that camera active and recall the preset on it.
async function recallPreset(slug: string, n: number) {
  active.value = slug
  await cmd.run(() => cameraApi(slug).presetRecall(n), { refresh: ['pantilt', 'zoom', 'focus'] })
  queryClient.invalidateQueries({ queryKey: presetsKey(slug) })
}

// NativeSelect hands back the option value as a string.
const rate = computed({
  get: () => String(statusRate.value),
  set: (v: string) => (statusRate.value = Number(v)),
})
const refreshAll = () => queryClient.refetchQueries({ queryKey: ['ptzf'], type: 'active' })
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader>
      <template #title>{{ broadcast.data.value?.name ?? 'Broadcast' }}</template>
      <template v-if="broadcast.data.value?.description" #subtitle>{{ broadcast.data.value.description }}</template>
      <template #actions>
        <IconButton label="Edit broadcast" icon="edit" :to="`/broadcasts/${id}/edit`" />
        <IconButton label="Back to broadcasts" icon="back" to="/broadcasts" />
      </template>
    </PageHeader>

    <QueryState
      :data="broadcast.data.value"
      :pending="broadcast.isPending.value"
      :error="broadcast.error.value"
      fallback="Could not load the broadcast."
    >
      <template #default="{ data }">
        <p v-if="!data.cameras.length" class="muted">
          This broadcast has no cameras. <RouterLink :to="`/broadcasts/${id}/edit`" class="link">Add some</RouterLink>.
        </p>

        <div v-else class="flex flex-col gap-6">
          <ShotButtons :broadcast="data" />

          <div class="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" :aria-expanded="showCameras" @click="showCameras = !showCameras">
              <ChevronUp v-if="showCameras" />
              <ChevronDown v-else />
              {{ showCameras ? 'Hide cameras & controls' : 'Show cameras & controls' }}
            </Button>
            <template v-if="showCameras">
              <!-- NativeSelect fills its parent's width, so the wrapper sets it. -->
              <div class="w-20 shrink-0">
                <NativeSelect v-model="rate" class="h-8 text-xs" aria-label="Auto-refresh rate" title="Auto-refresh rate">
                  <option v-for="r in statusRates" :key="r.ms" :value="String(r.ms)">{{ r.label }}</option>
                </NativeSelect>
              </div>
              <Button variant="ghost" size="icon-sm" aria-label="Refresh all cameras" title="Refresh all cameras" @click="refreshAll">
                <RefreshCw />
              </Button>
            </template>
          </div>

          <template v-if="showCameras">
          <!-- One tile per row on phones; wider screens fit as many ~15rem tiles as there is room for. -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(15rem,1fr))]">
            <CameraTile
              v-for="(c, i) in data.cameras"
              :key="c.slug"
              :camera="c"
              :index="i"
              :active="c.slug === active"
              @select="active = c.slug"
              @recall-preset="(n) => recallPreset(c.slug, n)"
            />
          </div>

          <div class="flex flex-col gap-3">
            <h2 class="text-base font-semibold">
              Controlling <span class="text-primary">{{ activeCamera?.name ?? '—' }}</span>
              <RouterLink v-if="activeCamera" :to="`/cameras/${activeCamera.slug}`" class="link ml-2 text-xs font-normal">
                all controls
              </RouterLink>
            </h2>
            <div
              v-if="cmd.error.value"
              class="flex items-start gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm"
            >
              <MutationError :error="cmd.error.value" fallback="Command failed." class="flex-1" />
              <button type="button" class="muted hover:text-foreground" aria-label="Dismiss" @click="cmd.clearError">
                ✕
              </button>
            </div>
            <!-- Keyed by camera: switching unmounts the panels, which stops any held move on the old camera. -->
            <div v-if="active" :key="active" class="grid items-start gap-4 lg:grid-cols-2">
              <PanTiltPanel :api="api" :cmd="cmd" :status="status.data.value" />
              <div class="flex flex-col gap-4">
                <ZoomFocusPanel :api="api" :cmd="cmd" :status="status.data.value" />
              </div>
            </div>
          </div>
          </template>
        </div>
      </template>
    </QueryState>
  </div>
</template>
