<script setup lang="ts">
// Picks what the - / + keys drive (Zoom, Focus, Iris, Shutter, Gain, Bright); remembered per browser.
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { plusMinusTarget, plusMinusTargets } from '@/lib/plusMinus'

const label = '-/+ Keys'
</script>

<template>
  <label class="flex shrink-0 items-center gap-2 text-sm font-medium">
    {{ label }}
    <!-- NativeSelect fills its parent's width, so the wrapper sets it. -->
    <div class="w-28">
      <NativeSelect v-model="plusMinusTarget" class="h-8 text-xs" title="What the - and + keys drive">
        <option v-for="t in plusMinusTargets" :key="t.value" :value="t.value">{{ t.label }}</option>
      </NativeSelect>
    </div>
  </label>
</template>
