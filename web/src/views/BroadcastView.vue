<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useDocumentVisibility, useEventListener } from '@vueuse/core'
import { ChevronDown, ChevronUp, RefreshCw } from '@lucide/vue'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Button } from '@arkangle/govue-web/ui/button'
import AtemPanel from '@/components/AtemPanel.vue'
import RateSelect from '@/components/RateSelect.vue'
import PlusMinusSelect from '@/components/PlusMinusSelect.vue'
import CameraTile from '@/components/CameraTile.vue'
import { normalizeKey } from '@/lib/cameraKeys'
import PanTiltPanel from '@/components/PanTiltPanel.vue'
import ZoomFocusPanel from '@/components/ZoomFocusPanel.vue'
import ImagePanel from '@/components/ImagePanel.vue'
import ShotButtons from '@/components/ShotButtons.vue'
import { cameraApi, getBroadcast } from '@/lib/api'
import { presetsKey, statusKey, useCommand } from '@/lib/useCommand'
import { usePtzf } from '@/lib/usePtzf'
import { ignored, usePtzKeys } from '@/lib/usePtzKeys'
import { statusRate } from '@/lib/statusRate'
import { provideSwitcher } from '@/lib/useAtem'
import { useLiveGuard } from '@/lib/useLiveGuard'

const props = defineProps<{ id: number }>()
const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()

const broadcast = useQuery({
  queryKey: computed(() => ['broadcast', props.id]),
  queryFn: () => getBroadcast(props.id),
})
const cameras = computed(() => broadcast.data.value?.cameras ?? [])
// Tally badges on this page follow the broadcast's switcher, if it has one.
const switcherId = computed(() => broadcast.data.value?.atem_switcher?.id ?? 0)
provideSwitcher(switcherId)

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

// Protect? with the active camera live: no moves or setting changes on it.
const guard = useLiveGuard(switcherId)
const protectedNow = computed(() => guard.guarding.value && !!active.value && guard.isLive(active.value))
// The lock follows the switcher state at its chosen refresh rate; cuts made in
// camops update that state at once.

// Arrows pan/tilt and -/+ drive the chosen setting on the active camera, shown controls or not.
usePtzKeys(active, api, cmd, () => protectedNow.value)
// The camera tiles are always shown (and poll); the active camera's controls
// start hidden.
const showControls = ref(false)
const status = usePtzf(computed(() => (showControls.value ? active.value : '')))
// The image controls need the full status (mirror, flip…): read for the
// active camera only, while controls are shown, at the cameras' rate.
const visible = useDocumentVisibility()
const imageStatus = useQuery({
  queryKey: computed(() => statusKey(active.value)),
  queryFn: () => api.value.status(),
  enabled: computed(() => showControls.value && !!active.value),
  refetchInterval: computed(() => (visible.value === 'visible' && statusRate.value > 0 ? statusRate.value : false)),
})

// Each camera's key (set on the Edit Broadcast page) selects it, unless
// typing, in a dialog, with Ctrl, Alt or Meta, or on the keypad (presets). A matched key's browser
// action is cancelled, so F5 selects a camera instead of reloading.
useEventListener(
  window,
  'keydown',
  (e: KeyboardEvent) => {
    if (e.ctrlKey || e.metaKey || e.altKey || ignored(e) || e.code.startsWith('Numpad')) return
    const k = normalizeKey(e.key)
    const cam = k ? cameras.value.find((c) => c.key === k) : undefined
    if (!cam) return
    e.preventDefault()
    e.stopPropagation()
    active.value = cam.slug
  },
  { capture: true },
)

// v shows or hides the camera controls (lower case only, like c a p; not while held down).
useEventListener(
  window,
  'keydown',
  (e: KeyboardEvent) => {
    if (e.key !== 'v' || e.ctrlKey || e.metaKey || e.altKey || ignored(e)) return
    e.preventDefault()
    e.stopPropagation()
    if (!e.repeat) showControls.value = !showControls.value
  },
  { capture: true },
)

// A tile's preset chip: make that camera active and recall the preset on it.
async function recallPreset(slug: string, n: number) {
  active.value = slug
  await cmd.run(() => cameraApi(slug).presetRecall(n), { refresh: ['pantilt', 'zoom', 'focus'] })
  queryClient.invalidateQueries({ queryKey: presetsKey(slug) })
}

const refreshAll = () => queryClient.refetchQueries({ queryKey: ['ptzf'], type: 'active' })
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader>
      <template #title>{{ broadcast.data.value?.name ?? 'Broadcast' }}</template>
      <template v-if="broadcast.data.value?.description" #subtitle>{{ broadcast.data.value.description }}</template>
      <template #actions>
        <IconButton label="Edit Broadcast" icon="edit" :to="`/broadcasts/${id}/edit`" />
        <IconButton label="Back to Broadcasts" icon="back" to="/broadcasts" />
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
          <AtemPanel
            v-if="data.atem_switcher"
            :cameras="data.cameras"
            :switcher-id="data.atem_switcher.id"
            :switcher-name="data.atem_switcher.name"
            :active="active"
          />
          <!-- The camera tiles: a column right of Buttons on wide screens (lg); a row below it that scrolls
               sideways on medium ones (the padding keeps the active tile's ring from being clipped); a
               full-width column below it on small ones. -->
          <div class="flex flex-col gap-6 lg:flex-row lg:items-start">
            <div class="min-w-0 lg:flex-1">
              <ShotButtons :broadcast="data" :active="active" />
            </div>
            <div class="flex flex-col gap-3 md:flex-row md:overflow-x-auto md:p-1 lg:w-64 lg:shrink-0 lg:flex-col lg:overflow-visible lg:p-0">
              <CameraTile
                v-for="c in data.cameras"
                :key="c.slug"
                class="md:w-60 md:shrink-0 lg:w-auto"
                :camera="c"
                :shortcut="c.key"
                :active="c.slug === active"
                @select="active = c.slug"
                @recall-preset="(n) => recallPreset(c.slug, n)"
              />
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" :aria-expanded="showControls" @click="showControls = !showControls">
              <ChevronUp v-if="showControls" />
              <ChevronDown v-else />
              {{ showControls ? 'Hide Controls' : 'Show Controls' }}
            </Button>
            <RateSelect v-model="statusRate" label="Camera Auto-Refresh Rate" />
            <PlusMinusSelect />
            <Button variant="ghost" size="icon-sm" aria-label="Refresh All Cameras" title="Refresh All Cameras" @click="refreshAll">
              <RefreshCw />
            </Button>
          </div>

          <p
            v-if="protectedNow"
            class="-mt-2 rounded-md border border-warning bg-warning/15 px-3 py-2 text-sm"
            role="status"
          >
            <span class="font-medium">{{ activeCamera?.name }}</span> is live: moves and settings are protected. Untick
            Protect? or cut away to change them.
          </p>

          <template v-if="showControls">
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
            <!-- Wide screens: Pan/Tilt, Zoom and Focus on the left; the image controls on the right. -->
            <div v-if="active" :key="active" class="grid items-start gap-4 lg:grid-cols-2">
              <div class="flex flex-col gap-4">
                <PanTiltPanel :api="api" :cmd="cmd" :status="status.data.value" :locked="protectedNow" />
                <ZoomFocusPanel :api="api" :cmd="cmd" :status="status.data.value" :locked="protectedNow" />
              </div>
              <ImagePanel :api="api" :cmd="cmd" :status="imageStatus.data.value" stacked :locked="protectedNow" />
            </div>
          </div>
          </template>
        </div>
      </template>
    </QueryState>
  </div>
</template>
