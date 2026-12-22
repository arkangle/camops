<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Flower, Mountain, ZoomIn, ZoomOut } from '@lucide/vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import HoldButton from './HoldButton.vue'
import { useHold } from '@/lib/useHold'
import { focusSpeed, zoomSpeed } from '@/lib/ptzSpeed'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { focusAuto, focusManual } from '@/lib/focusMode'
import { FOCUS_MAX, ZOOM_MAX, type Status } from '@/types'

// only: show just the Zoom or just the Focus card (both by default).
// only: show just the Zoom or just the Focus card (both by default).
// locked: Protect? on the live camera; every control but Use Current is disabled.
const props = defineProps<{ api: CameraApi; cmd: Command; status?: Status; only?: 'zoom' | 'focus'; locked?: boolean }>()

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
const focusHold = useHold(() => props.cmd.run(() => props.api.focusStop(), { refresh: ['focus'] }))
// A disabled button gets no pointer-up: stop held moves when locked.
watch(
  () => props.locked,
  (l) => {
    if (!l) return
    zoomHold.release()
    focusHold.release()
  },
)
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

// The slider follows the camera until the user grabs it, like zoom's; letting
// go focuses there and fills the field.
const focusSlider = ref(0)
const draggingFocus = ref(false)
watch(
  () => props.status?.focus,
  (f) => {
    if (f != null && !draggingFocus.value) focusSlider.value = f
  },
  { immediate: true },
)
const focusMax = computed(() => Math.max(FOCUS_MAX, props.status?.focus ?? 0))
function slideFocus() {
  draggingFocus.value = false
  focusTarget.value = String(focusSlider.value)
  props.cmd.run(() => props.api.setFocus(focusSlider.value), { refresh: ['focus'] })
}

// When the camera turns to manual (Manual button, the f key, or anyone else),
// the field takes the position it's holding.
watch(
  () => [props.status?.focus_mode, props.status?.focus] as const,
  ([mode, f], [was]) => {
    if (mode === 'manual' && was !== 'manual' && f != null) focusTarget.value = String(f)
  },
)

// Manual: switch to manual, holding focus where autofocus left it, and fill
// the field with that position.
const switchingToManual = ref(false)
async function toManual() {
  switchingToManual.value = true
  try {
    const pos = await focusManual(props.cmd, props.api)
    if (pos != null) focusTarget.value = String(pos)
  } finally {
    switchingToManual.value = false
  }
}

// Reads the camera's focus now and fills the field; it doesn't move the camera.
const readingFocus = ref(false)
async function useCurrentFocus() {
  readingFocus.value = true
  try {
    const r = await props.cmd.run(() => props.api.getFocus(), { refresh: ['focus'] })
    if (r) focusTarget.value = String(r.position)
  } finally {
    readingFocus.value = false
  }
}
</script>

<template>
  <Card v-if="only !== 'focus'">
    <h3 class="text-sm font-semibold">Zoom</h3>
    <fieldset :disabled="locked" class="contents">
    <div class="flex flex-wrap items-center gap-3">
      <HoldButton label="Zoom Out (Wide)" class="size-12" v-bind="zoomHold.handlers(zoom('wide'))">
        <ZoomOut class="size-5" />
      </HoldButton>
      <HoldButton label="Zoom In (Tele)" class="size-12" v-bind="zoomHold.handlers(zoom('tele'))">
        <ZoomIn class="size-5" />
      </HoldButton>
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
    </fieldset>
  </Card>

  <Card v-if="only !== 'zoom'">
    <div class="flex items-center gap-3">
      <h3 class="text-sm font-semibold">Focus</h3>
      <fieldset :disabled="locked" class="ml-auto flex gap-1">
        <Button
          size="sm"
          :variant="status?.focus_mode === 'auto' ? 'default' : 'outline'"
          @click="focusAuto(cmd, api)"
        >
          Auto
        </Button>
        <Button
          size="sm"
          :variant="manual ? 'default' : 'outline'"
          :disabled="switchingToManual"
          title="Switch to manual, holding focus where it is now"
          @click="toManual"
        >
          Manual
        </Button>
      </fieldset>
    </div>
    <fieldset :disabled="locked" class="contents">
    <div class="flex flex-wrap items-center gap-3">
      <HoldButton label="Focus Near" :disabled="!manual" class="size-12" v-bind="focusHold.handlers(focus('near'))">
        <Flower class="size-5" />
      </HoldButton>
      <HoldButton label="Focus Far" :disabled="!manual" class="size-12" v-bind="focusHold.handlers(focus('far'))">
        <Mountain class="size-5" />
      </HoldButton>
    </div>
    <label class="flex flex-col gap-1 text-sm">
      <span class="font-medium">
        Position <span class="num muted">{{ focusSlider }} / {{ focusMax }}</span>
      </span>
      <input
        v-model.number="focusSlider"
        type="range"
        min="0"
        :max="focusMax"
        step="64"
        class="accent-primary disabled:opacity-50"
        :disabled="!manual"
        @pointerdown="draggingFocus = true"
        @change="slideFocus"
      />
    </label>
    </fieldset>
    <div class="flex flex-wrap items-center gap-2">
      <fieldset :disabled="locked" class="contents">
      <form class="flex items-center gap-2" @submit.prevent="setFocus">
        <Input v-model="focusTarget" type="number" min="0" max="65535" class="w-28" aria-label="Focus Position" />
        <Button type="submit" variant="outline" size="sm" :disabled="!manual">Set Position</Button>
      </form>
      <Button variant="outline" size="sm" @click="cmd.run(() => api.focusOnePush(), { refresh: ['focus'] })">One-Push AF</Button>
      <Button variant="outline" size="sm" :disabled="!manual" @click="cmd.run(() => api.focusInfinity(), { refresh: ['focus'] })">
        Infinity
      </Button>
      </fieldset>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="readingFocus"
        title="Fill the field with the camera's current focus position"
        @click="useCurrentFocus"
      >
        Use Current
      </Button>
    </div>
    <p v-if="!manual" class="muted text-xs">Focus moves need manual mode.</p>
  </Card>
</template>
