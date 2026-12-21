<script setup lang="ts">
// The move speeds for pan, tilt, zoom and focus, shared by every control and
// the keyboard on all pages. Saved when a slider is let go, and on Reset.
import type { Ref } from 'vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import { focusSpeed, panSpeed, resetSpeeds, speedDefaults, tiltSpeed, zoomSpeed } from '@/lib/ptzSpeed'
import { useSavePreferences } from '@/lib/preferences'
import type { PreferenceName } from '@/types'

const speeds: PreferenceName[] = ['pan_speed', 'tilt_speed', 'zoom_speed', 'focus_speed']
const save = useSavePreferences()
function reset() {
  resetSpeeds()
  save.mutate(speeds)
}

const sliders: { label: string; name: PreferenceName; value: Ref<number>; min: number; max: number }[] = [
  { label: 'Pan', name: 'pan_speed', value: panSpeed, min: 1, max: 24 },
  { label: 'Tilt', name: 'tilt_speed', value: tiltSpeed, min: 1, max: 20 },
  { label: 'Zoom', name: 'zoom_speed', value: zoomSpeed, min: 0, max: 7 },
  { label: 'Focus', name: 'focus_speed', value: focusSpeed, min: 0, max: 7 },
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
      <Button variant="ghost" size="sm" class="ml-auto" :disabled="isDefault()" @click="reset">Reset</Button>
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
          @change="save.mutate([s.name])"
        />
      </label>
    </div>
    <MutationError :error="save.error.value" fallback="Could not save the speeds." />
  </Card>
</template>
