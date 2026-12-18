<script setup lang="ts">
// A compact auto-refresh rate picker (Off, 1s … 30s), bound to a number of ms.
import { computed } from 'vue'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { statusRates } from '@/lib/statusRate'

const model = defineModel<number>({ required: true })
withDefaults(defineProps<{ label?: string }>(), { label: 'Auto-refresh rate' })

// NativeSelect hands back the option value as a string.
const value = computed({
  get: () => String(model.value),
  set: (v: string) => (model.value = Number(v)),
})
</script>

<template>
  <!-- NativeSelect fills its parent's width, so the wrapper sets it. -->
  <div class="w-20 shrink-0">
    <NativeSelect v-model="value" class="h-8 text-xs" :aria-label="label" :title="label">
      <option v-for="r in statusRates" :key="r.ms" :value="String(r.ms)">{{ r.label }}</option>
    </NativeSelect>
  </div>
</template>
