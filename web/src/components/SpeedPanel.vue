<script setup lang="ts">
// The move speeds for pan, tilt, zoom and focus, shared by every control and
// the keyboard on all pages.
import type { Ref } from 'vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { focusSpeed, panSpeed, resetSpeeds, speedDefaults, tiltSpeed, zoomSpeed } from '@/lib/ptzSpeed'

const sliders: { label: string; value: Ref<number>; min: number; max: number }[] = [
  { label: 'Pan', value: panSpeed, min: 1, max: 24 },
  { label: 'Tilt', value: tiltSpeed, min: 1, max: 20 },
  { label: 'Zoom', value: zoomSpeed, min: 0, max: 7 },
  { label: 'Focus', value: focusSpeed, min: 0, max: 7 },
]
const isDefault = () =>
  panSpeed.value === speedDefaults.pan &&
  tiltSpeed.value === speedDefaults.tilt &&
  zoomSpeed.value === speedDefaults.zoom &&
  focusSpeed.value === speedDefaults.focus
</script>

<template>
  <Card>
    <div class="flex items-center gap-2">
      <h3 class="text-sm font-semibold">Speed</h3>
      <Button variant="ghost" size="sm" class="ml-auto" :disabled="isDefault()" @click="resetSpeeds">Reset</Button>
    </div>
    <div class="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
      <label v-for="s in sliders" :key="s.label" class="flex flex-col gap-1">
        <span class="flex items-baseline gap-2">
          <span class="font-medium">{{ s.label }}</span>
          <span class="num">{{ s.value.value }}</span>
          <span class="muted ml-auto text-xs">{{ s.min }}–{{ s.max }}</span>
        </span>
        <input
          v-model.number="s.value.value"
          type="range"
          :min="s.min"
          :max="s.max"
          class="accent-primary"
          :aria-label="`${s.label} Speed`"
        />
      </label>
    </div>
  </Card>
</template>
