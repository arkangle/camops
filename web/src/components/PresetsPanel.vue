<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import HoldFill from './HoldFill.vue'
import type { CameraApi } from '@/lib/api'
import { presetsKey, type Command } from '@/lib/useCommand'
import { useLongPress } from '@/lib/useLongPress'
import { presetKeyHeld, presetUsed } from '@/lib/usePresetKeys'
import { confirmChanges } from '@/lib/confirmSetting'
import { presetColumns, presetCount, presetOrder } from '@/lib/preferences'
import { recallClass, selectedClass, storeClass, type LastAction } from '@/lib/buttonStyles'
import type { PresetRecord } from '@/types'

const props = defineProps<{ slug: string; api: CameraApi; cmd: Command }>()
const queryClient = useQueryClient()

// Presets camops has recorded as set (VISCA can't be asked).
const presets = useQuery({
  queryKey: computed(() => presetsKey(props.slug)),
  queryFn: () => props.api.listPresets(),
})
const known = computed(() => new Map((presets.data.value ?? []).map((p) => [p.number, p])))
const refreshPresets = () => queryClient.invalidateQueries({ queryKey: presetsKey(props.slug) })

// 1..N quick buttons, N from the Settings page's preset count (keypad order for 9).
const quick = computed(() => presetOrder(presetCount.value))
// Set presets without a quick button, shown as chips.
const others = computed(() =>
  (presets.data.value ?? []).filter((p) => p.number < 1 || p.number > presetCount.value),
)

const n = ref<string | number>(1)
const last = ref<number | null>(null)
// How `last` was chosen: green after a recall, blue after a store, red after a clear.
const lastAction = ref<LastAction>('recall')

function preset(): number | null {
  const v = Number(n.value)
  return Number.isInteger(v) && v >= 0 && v <= 254 ? v : null
}

const time = (s: string | null) => (s ? new Date(s).toLocaleString() : '')
function describe(p: number): string {
  const r: PresetRecord | undefined = known.value.get(p)
  if (!r) return `Preset ${p}: not known to be set`
  return [
    `Preset ${p}`,
    `stored ${time(r.stored_at)}`,
    r.recalled_at ? `recalled ${time(r.recalled_at)}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

async function recall(p: number) {
  n.value = p // the Any preset box follows the last preset used
  last.value = p
  lastAction.value = 'recall'
  await props.cmd.run(() => props.api.presetRecall(p), { refresh: ['pantilt', 'zoom', 'focus'] })
  refreshPresets()
}

// Stores the camera's current position as preset p, asking first if Confirm? is ticked.
async function storePreset(p: number) {
  const ok =
    !confirmChanges.value ||
    (await confirm({
      title: `Store Preset ${p}?`,
      description: "Saves the camera's current position, zoom and focus, replacing what preset " + p + ' held.',
      confirmLabel: 'Store',
    }))
  if (!ok) return
  n.value = p
  last.value = p
  lastAction.value = 'store'
  await props.cmd.run(() => props.api.presetStore(p), { refresh: false })
  refreshPresets()
}

async function clear() {
  const p = preset()
  if (p === null) return
  const ok =
    !confirmChanges.value || (await confirm({ title: `Clear Preset ${p}?`, confirmLabel: 'Clear', destructive: true }))
  if (!ok) return
  last.value = p
  lastAction.value = 'clear'
  await props.cmd.run(() => props.api.presetClear(p), { refresh: false })
  refreshPresets()
}

// Quick buttons: click recalls, hold 2s stores.
const press = useLongPress<number>()
// The keypad keys (usePresetKeys) do the same; show their hold and result here too.
const keyHeld = (p: number) => presetKeyHeld.value?.slug === props.slug && presetKeyHeld.value.n === p
presetUsed.on(({ slug, n: p, action }) => {
  if (slug !== props.slug) return
  n.value = p
  last.value = p
  lastAction.value = action
})
</script>

<template>
  <Card>
    <h3 class="text-sm font-semibold">Recall</h3>
    <!-- Rows and columns close to square: 3×3, 4×3 or 4×4. -->
    <div class="grid max-w-md gap-2" :class="presetColumns(presetCount) === 3 ? 'grid-cols-3' : 'grid-cols-4'">
      <Button
        v-for="p in quick"
        :key="p"
        :variant="last === p ? 'default' : 'outline'"
        class="relative h-12 touch-none overflow-hidden text-base select-none"
        :class="last === p && selectedClass[lastAction]"
        :title="describe(p)"
        v-bind="press.bind(p, { short: () => recall(p), long: () => storePreset(p) })"
      >
        <HoldFill v-if="press.holding.value === p || keyHeld(p)" />
        <span class="relative">{{ p }}</span>
        <!-- Set (as far as camops knows): a dot in the corner. -->
        <span
          v-if="known.has(p)"
          class="absolute top-1.5 right-1.5 size-1.5 rounded-full bg-current opacity-70"
          aria-label="set"
        />
      </Button>
    </div>
    <p class="muted text-xs">
      Click to recall; hold 2s to store the current position there. A dot marks presets camops knows are set.
    </p>
  </Card>
  <Card>
    <h3 class="text-sm font-semibold">Any Preset (0–254)</h3>
    <div class="flex flex-wrap items-center gap-2">
      <Input v-model="n" type="number" min="0" max="254" class="w-24" aria-label="Preset Number" />
      <Button variant="outline" :class="recallClass" :disabled="preset() === null" @click="recall(preset()!)">
        Recall
      </Button>
      <Button variant="outline" :class="storeClass" :disabled="preset() === null" @click="storePreset(preset()!)">
        Store
      </Button>
      <Button variant="destructive-outline" :disabled="preset() === null" @click="clear">Clear</Button>
      <label class="flex items-center gap-1.5 text-sm">
        <Checkbox v-model="confirmChanges" />
        Confirm?
      </label>
    </div>
    <div v-if="others.length" class="flex flex-wrap items-center gap-1.5 text-sm">
      <span class="muted text-xs">Also set:</span>
      <Button
        v-for="p in others"
        :key="p.number"
        size="xs"
        variant="outline"
        :title="describe(p.number)"
        @click="n = p.number"
      >
        {{ p.number }}
      </Button>
    </div>
    <p class="muted text-xs">VISCA can't write preset values directly: move the camera, then store.</p>
  </Card>
</template>
