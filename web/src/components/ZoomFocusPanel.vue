<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ZoomIn, ZoomOut } from '@lucide/vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import HoldButton from './HoldButton.vue'
import { useHold } from '@/lib/useHold'
import { zoomSpeed } from '@/lib/ptzSpeed'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { ZOOM_MAX, type Status } from '@/types'

const props = defineProps<{ api: CameraApi; cmd: Command; status?: Status }>()

// ---- zoom
const zoomHold = useHold(() => props.cmd.run(() => props.api.zoomStop(), { refresh: ['zoom'] }))
const zoom = (d: 'tele' | 'wide') => () =>
  props.cmd.run(() => props.api.zoomDrive(d, zoomSpeed.value), { refresh: false })

// The slider follows the camera until the user grabs it.
const zoomTarget = ref(0)
const draggingZoom = ref(false)
watch(
  () => props.status?.zoom,
  (z) => {
    if (z != null && !draggingZoom.value) zoomTarget.value = z
  },
  { immediate: true },
)
function setZoom() {
  draggingZoom.value = false
  props.cmd.run(() => props.api.setZoom(zoomTarget.value), { refresh: ['zoom'] })
}

// ---- focus
const manual = computed(() => props.status?.focus_mode === 'manual')
const focusSpeed = ref(3)
const focusHold = useHold(() => props.cmd.run(() => props.api.focusStop(), { refresh: ['focus'] }))
const focus = (d: 'near' | 'far') => () =>
  props.cmd.run(() => props.api.focusDrive(d, focusSpeed.value), { refresh: false })

const focusTarget = ref('')
watch(
  () => props.status?.focus,
  (f) => {
    if (f != null && focusTarget.value === '') focusTarget.value = String(f)
  },
  { immediate: true },
)
function setFocus() {
  const n = Number(focusTarget.value)
  if (Number.isFinite(n)) props.cmd.run(() => props.api.setFocus(n), { refresh: ['focus'] })
}
</script>

<template>
  <Card>
    <div class="flex items-baseline gap-2">
      <h3 class="text-sm font-semibold">Zoom</h3>
      <span class="muted text-xs">Hold - / = to zoom out / in.</span>
    </div>
    <div class="flex flex-wrap items-center gap-3">
      <HoldButton label="Zoom Out (Wide)" class="size-12" v-bind="zoomHold.handlers(zoom('wide'))">
        <ZoomOut class="size-5" />
      </HoldButton>
      <HoldButton label="Zoom In (Tele)" class="size-12" v-bind="zoomHold.handlers(zoom('tele'))">
        <ZoomIn class="size-5" />
      </HoldButton>
      <label class="flex flex-1 flex-col gap-1 text-sm">
        <span class="font-medium">Speed <span class="num muted">{{ zoomSpeed }}</span></span>
        <input v-model.number="zoomSpeed" type="range" min="0" max="7" class="accent-primary" />
      </label>
    </div>
    <label class="flex flex-col gap-1 text-sm">
      <span class="font-medium">
        Position <span class="num muted">{{ zoomTarget }} / {{ ZOOM_MAX }}</span>
      </span>
      <input
        v-model.number="zoomTarget"
        type="range"
        min="0"
        :max="ZOOM_MAX"
        step="64"
        class="accent-primary"
        @pointerdown="draggingZoom = true"
        @change="setZoom"
      />
    </label>
  </Card>

  <Card>
    <div class="flex items-center gap-3">
      <h3 class="text-sm font-semibold">Focus</h3>
      <div class="ml-auto flex gap-1">
        <Button
          size="sm"
          :variant="status?.focus_mode === 'auto' ? 'default' : 'outline'"
          @click="cmd.run(() => api.setFocusMode('auto'), { refresh: ['focus'] })"
        >
          Auto
        </Button>
        <Button
          size="sm"
          :variant="manual ? 'default' : 'outline'"
          @click="cmd.run(() => api.setFocusMode('manual'), { refresh: ['focus'] })"
        >
          Manual
        </Button>
      </div>
    </div>
    <div class="flex flex-wrap items-center gap-3">
      <HoldButton label="Near" :disabled="!manual" class="h-10 px-4 text-sm" v-bind="focusHold.handlers(focus('near'))" />
      <HoldButton label="Far" :disabled="!manual" class="h-10 px-4 text-sm" v-bind="focusHold.handlers(focus('far'))" />
      <label class="flex flex-1 flex-col gap-1 text-sm">
        <span class="font-medium">Speed <span class="num muted">{{ focusSpeed }}</span></span>
        <input v-model.number="focusSpeed" type="range" min="0" max="7" class="accent-primary" />
      </label>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <form class="flex items-center gap-2" @submit.prevent="setFocus">
        <Input v-model="focusTarget" type="number" min="0" max="65535" class="w-28" aria-label="Focus Position" />
        <Button type="submit" variant="outline" size="sm" :disabled="!manual">Set Position</Button>
      </form>
      <Button variant="outline" size="sm" @click="cmd.run(() => api.focusOnePush(), { refresh: ['focus'] })">One-Push AF</Button>
      <Button variant="outline" size="sm" :disabled="!manual" @click="cmd.run(() => api.focusInfinity(), { refresh: ['focus'] })">
        Infinity
      </Button>
    </div>
    <p v-if="!manual" class="muted text-xs">Focus moves need manual mode.</p>
  </Card>
</template>
