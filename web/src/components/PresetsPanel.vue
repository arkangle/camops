<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { confirm } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'

const props = defineProps<{ api: CameraApi; cmd: Command }>()

const quick = Array.from({ length: 16 }, (_, i) => i + 1)
const n = ref<string | number>(1)
const last = ref<number | null>(null)
// How `last` was chosen: its button shows green after a recall, blue after a
// store, red after a clear.
const lastAction = ref<'recall' | 'store' | 'clear'>('recall')
// When checked, Store and Clear ask before changing a preset. Remembered across reloads.
const confirmStore = useLocalStorage('camops.confirmPresetStore', true)

function preset(): number | null {
  const v = Number(n.value)
  return Number.isInteger(v) && v >= 0 && v <= 254 ? v : null
}

async function recall(p: number) {
  last.value = p
  lastAction.value = 'recall'
  await props.cmd.run(() => props.api.presetRecall(p), { refresh: ['pantilt', 'zoom', 'focus'] })
}

// Stores the camera's current position as preset p, asking first if Confirm? is ticked.
async function storePreset(p: number) {
  const ok =
    !confirmStore.value ||
    (await confirm({
      title: `Store preset ${p}?`,
      description: "Saves the camera's current position, zoom and focus, replacing what preset " + p + ' held.',
      confirmLabel: 'Store',
    }))
  if (!ok) return
  last.value = p
  lastAction.value = 'store'
  await props.cmd.run(() => props.api.presetStore(p), { refresh: false })
}

// Quick buttons: a click recalls; holding one for HOLD_MS
// stores there instead. The click that follows a completed hold is swallowed.
const HOLD_MS = 2000
// The blue sweep starts only once a press has lasted SHOW_MS, so ordinary
// clicks don't flash.
const SHOW_MS = 250
const holding = ref<number | null>(null)
let timer: ReturnType<typeof setTimeout> | undefined
let showTimer: ReturnType<typeof setTimeout> | undefined
let swallowClick = false

function holdStart(e: PointerEvent, p: number) {
  swallowClick = false // a finished hold released off the button leaves no click to swallow
  if (e.button !== 0) return
  cancelHold()
  showTimer = setTimeout(() => (holding.value = p), SHOW_MS)
  timer = setTimeout(() => {
    holding.value = null
    swallowClick = true
    storePreset(p)
  }, HOLD_MS)
}

function cancelHold() {
  clearTimeout(timer)
  clearTimeout(showTimer)
  holding.value = null
}

function onQuickClick(p: number) {
  if (swallowClick) {
    swallowClick = false
    return
  }
  recall(p)
}

onBeforeUnmount(cancelHold)

// Tinted outline buttons in the style of Clear's destructive-outline: green
// recalls, blue (the --info token in main.css) stores.
const recallClass =
  'border-success/40 text-success hover:bg-success/10 hover:text-success dark:border-success/50 dark:hover:bg-success/10'
// The selected quick button after a store: solid blue, as after a recall it's solid green.
const storedClass =
  'border-info bg-info text-primary-foreground hover:bg-info hover:text-primary-foreground ' +
  'dark:border-info dark:bg-info dark:hover:bg-info'
// The selected quick button after a clear: solid red.
const clearedClass =
  'border-destructive bg-destructive text-white hover:bg-destructive hover:text-white ' +
  'dark:border-destructive dark:bg-destructive dark:hover:bg-destructive'
const storeClass =
  'border-info/40 text-info hover:bg-info/10 hover:text-info dark:border-info/50 dark:hover:bg-info/10'

// Colour of the selected quick button by how it was chosen (recall keeps the green default).
const actionClass = { recall: '', store: storedClass, clear: clearedClass }

async function clear() {
  const p = preset()
  if (p === null) return
  const ok =
    !confirmStore.value || (await confirm({ title: `Clear preset ${p}?`, confirmLabel: 'Clear', destructive: true }))
  if (!ok) return
  last.value = p
  lastAction.value = 'clear'
  await props.cmd.run(() => props.api.presetClear(p), { refresh: false })
}
</script>

<template>
  <Card>
    <h3 class="text-sm font-semibold">Recall</h3>
    <div class="grid grid-cols-4 gap-2 sm:grid-cols-8">
      <Button
        v-for="p in quick"
        :key="p"
        :variant="last === p ? 'default' : 'outline'"
        class="relative h-12 touch-none overflow-hidden text-base select-none"
        :class="last === p && actionClass[lastAction]"
        @pointerdown="holdStart($event, p)"
        @pointerup="cancelHold"
        @pointerleave="cancelHold"
        @pointercancel="cancelHold"
        @contextmenu.prevent
        @click="onQuickClick(p)"
      >
        <!-- While held, blue sweeps across the button; it turns fully blue only once stored. -->
        <span
          v-if="holding === p"
          class="hold-fill absolute inset-0 bg-info/50"
          :style="{ animationDuration: `${HOLD_MS - SHOW_MS}ms` }"
          aria-hidden="true"
        />
        <span class="relative">{{ p }}</span>
      </Button>
    </div>
    <p class="muted text-xs">Click to recall; hold 2s to store the current position there.</p>
  </Card>
  <Card>
    <h3 class="text-sm font-semibold">Any preset (0–254)</h3>
    <div class="flex flex-wrap items-center gap-2">
      <Input v-model="n" type="number" min="0" max="254" class="w-24" aria-label="Preset number" />
      <Button variant="outline" :class="recallClass" :disabled="preset() === null" @click="recall(preset()!)">
        Recall
      </Button>
      <Button variant="outline" :class="storeClass" :disabled="preset() === null" @click="storePreset(preset()!)">
        Store
      </Button>
      <Button variant="destructive-outline" :disabled="preset() === null" @click="clear">Clear</Button>
      <label class="flex items-center gap-1.5 text-sm">
        <Checkbox v-model="confirmStore" />
        Confirm?
      </label>
    </div>
    <p class="muted text-xs">VISCA can't write preset values directly: move the camera, then store.</p>
  </Card>
</template>

<style scoped>
.hold-fill {
  transform-origin: left;
  animation: hold-fill linear forwards; /* duration set inline */
}
@keyframes hold-fill {
  from { transform: scaleX(0); }
  to { transform: scaleX(1); }
}
</style>
