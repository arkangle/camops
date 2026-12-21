<script setup lang="ts">
// A camera column's preset buttons. Normally one "Preset #N" per preset camops
// has recorded as stored; with `full`, slots 1..N as a grid (N from the
// Settings page's preset count; stored ones dotted), followed by any stored
// presets outside 1..N. Click/hold behaviour
// comes from the parent's long-press.
import { computed, toRef } from 'vue'
import { Button } from '@arkangle/govue-web/ui/button'
import HoldFill from './HoldFill.vue'
import { usePresets } from '@/lib/usePtzf'
import { presetColumns, presetCount } from '@/lib/preferences'
import { selectedClass, type LastAction } from '@/lib/buttonStyles'
import type { PresetRecord } from '@/types'

const props = defineProps<{
  slug: string
  /** Show slots 1..N as a grid. */
  full: boolean
  /** Presets the column already has as named buttons (hidden unless full). */
  exclude: number[]
  /** Selection state for preset n, or null. */
  selectedFor: (n: number) => LastAction | null
  holdingFor: (n: number) => boolean
  busyFor: (n: number) => boolean
  handlersFor: (n: number) => Record<string, unknown>
}>()

const quick = computed(() => Array.from({ length: presetCount.value }, (_, i) => i + 1))

const presets = usePresets(toRef(() => props.slug))
const known = computed(() => new Map((presets.data.value ?? []).map((p) => [p.number, p])))
// The "Preset #N" rows: stored presets, minus named ones; in full mode only those outside the grid.
const listed = computed(() =>
  (presets.data.value ?? []).filter((p) =>
    props.full ? p.number < 1 || p.number > presetCount.value : !props.exclude.includes(p.number),
  ),
)

const time = (s: string | null) => (s ? new Date(s).toLocaleString() : '')
function describe(n: number): string {
  const p: PresetRecord | undefined = known.value.get(n)
  if (!p) return `Preset ${n}: not stored`
  return [`Preset ${n}`, `stored ${time(p.stored_at)}`, p.recalled_at ? `recalled ${time(p.recalled_at)}` : '']
    .filter(Boolean)
    .join(' · ')
}
</script>

<template>
  <div v-if="full || listed.length" class="flex flex-col gap-2 border-t pt-2">
    <div v-if="full" class="grid gap-1" :class="presetColumns(presetCount) === 3 ? 'grid-cols-3' : 'grid-cols-4'">
      <Button
        v-for="n in quick"
        :key="n"
        size="sm"
        :variant="selectedFor(n) ? 'default' : 'outline'"
        class="relative touch-none overflow-hidden px-0 select-none"
        :class="selectedFor(n) && selectedClass[selectedFor(n)!]"
        :disabled="busyFor(n)"
        :title="describe(n)"
        v-bind="handlersFor(n)"
      >
        <HoldFill v-if="holdingFor(n)" />
        <span class="relative">{{ n }}</span>
        <span
          v-if="known.has(n)"
          class="absolute top-1 right-1 size-1 rounded-full bg-current opacity-70"
          aria-label="stored"
        />
      </Button>
    </div>
    <Button
      v-for="p in listed"
      :key="p.number"
      size="sm"
      :variant="selectedFor(p.number) ? 'default' : 'outline'"
      class="relative w-full touch-none overflow-hidden select-none"
      :class="selectedFor(p.number) && selectedClass[selectedFor(p.number)!]"
      :disabled="busyFor(p.number)"
      :title="describe(p.number)"
      v-bind="handlersFor(p.number)"
    >
      <HoldFill v-if="holdingFor(p.number)" />
      <span class="relative">Preset #{{ p.number }}</span>
    </Button>
  </div>
</template>
