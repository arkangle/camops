<script setup lang="ts">
// A switcher's Auto length, in frames (what the switcher counts in), saved with
// the switcher. camops sets it on the switcher when saved and again before each
// Auto. The seconds use the switcher's frame rate once connected.
import { computed, ref, watch } from 'vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import { atemMixRate } from '@/lib/api'
import { useAtem, useAtemCommand } from '@/lib/useAtem'

const props = defineProps<{ switcherId: number }>()

const atem = useAtem(() => props.switcherId)
const cmd = useAtemCommand(() => props.switcherId)
const d = computed(() => atem.data.value)
const saved = computed(() => d.value?.mix_frames ?? 0)

const input = ref('')
watch(saved, (n) => n && (input.value = String(n)), { immediate: true })
const frames = computed(() => {
  const v = Number(input.value)
  return String(input.value).trim() && Number.isInteger(v) ? v : 0
})
const valid = computed(() => frames.value >= 1 && frames.value <= 250)
const secs = (fps: number) => `${+(frames.value / fps).toFixed(2)}s`
const seconds = computed(() => {
  const fps = d.value?.connected ? d.value.frame_rate : 0
  return fps ? secs(fps) : [25, 30, 50, 60].map((f) => `${secs(f)} at ${f} fps`).join(' · ')
})
// The switcher's own length differs from the saved one (changed on its panel).
const drift = computed(() => d.value?.connected && d.value.mix_rate && d.value.mix_rate !== saved.value)
const submit = () => valid.value && cmd.run((id) => atemMixRate(id, frames.value))
</script>

<template>
  <Card>
    <h3 class="text-sm font-semibold">Auto Transition</h3>
    <form class="flex flex-wrap items-center gap-2 text-sm" @submit.prevent="submit">
      <label for="mix-frames" class="font-medium">Frames</label>
      <Input
        id="mix-frames"
        v-model="input"
        type="number"
        min="1"
        max="250"
        step="1"
        class="w-20"
        :class="!valid && 'border-destructive'"
      />
      <span v-if="!valid" class="error text-xs">1–250</span>
      <span v-else class="muted text-xs">≈ {{ seconds }}</span>
      <Button type="submit" variant="outline" size="sm" :disabled="!valid || cmd.busy.value || frames === saved">
        Save
      </Button>
    </form>
    <p v-if="drift" class="muted text-xs">
      The switcher is set to {{ d!.mix_rate }} frames; camops puts it back to {{ saved }} at the next Auto.
    </p>
    <p class="muted text-xs">
      How long Auto takes on this switcher. Saving sets it on the switcher when connected, and camops sets it again
      before each Auto, so a rate changed on the switcher itself is put back.
    </p>
    <MutationError v-if="cmd.error.value" :error="cmd.error.value" fallback="Could not save the Auto frames." />
  </Card>
</template>
