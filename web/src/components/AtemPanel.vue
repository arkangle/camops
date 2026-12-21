<script setup lang="ts">
// A broadcast's ATEM switcher: a Program row (click: straight to live), a Preview row
// (click: select preview), Cut and Auto. Only inputs with a camera assigned
// are shown, labelled with the camera's name, plus Black.
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useEventListener } from '@vueuse/core'
import { RefreshCw, Settings } from '@lucide/vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import RateSelect from '@/components/RateSelect.vue'
import { atemRate } from '@/lib/statusRate'
import { atemAuto, atemMixRate, atemCut, atemPreview, atemProgram } from '@/lib/api'
import { useAtem, useAtemCommand } from '@/lib/useAtem'
import { ignored } from '@/lib/usePtzKeys'
import type { AtemInput, Camera } from '@/types'

// active: the slug of the broadcast's active camera, which p puts on preview.
const props = defineProps<{ cameras: Camera[]; switcherId: number; switcherName: string; active: string }>()

const atem = useAtem(() => props.switcherId)
const cmd = useAtemCommand(() => props.switcherId)
const d = computed(() => atem.data.value)

// A note for p when the active camera isn't on any input; it clears when the
// active camera changes or a command goes through.
const note = ref('')
watch(
  () => props.active,
  () => (note.value = ''),
)
function previewActive() {
  const state = d.value!
  const input = state.inputs.find((i) => i.camera && i.camera === props.active)
  if (!input) {
    const cam = props.cameras.find((c) => c.slug === props.active)
    note.value = `${cam?.name ?? 'The active camera'} isn't on a switcher input.`
    return
  }
  note.value = ''
  if (input.number !== state.preview) cmd.run((id) => atemPreview(id, input.number))
}

// c cuts, a runs Auto, p puts the active camera on preview (upper case too, for
// Shift or Caps Lock). Same rules as the camera keys: not while typing, nor with
// Ctrl, Alt or Meta.
useEventListener(
  window,
  'keydown',
  (e: KeyboardEvent) => {
    const key = e.key.toLowerCase()
    if (key !== 'c' && key !== 'a' && key !== 'p') return
    if (e.ctrlKey || e.metaKey || e.altKey || ignored(e)) return
    e.preventDefault()
    e.stopPropagation()
    if (e.repeat || !d.value?.connected || cmd.busy.value) return
    if (key === 'p') return previewActive()
    note.value = ''
    if (key === 'c') cmd.run(atemCut)
    else if (!d.value.in_transition) cmd.run(atemAuto)
  },
  { capture: true },
)

// Inputs a camera is assigned to (on the switcher's page), then
// Black (input 0) last.
const inputs = computed(() => {
  const list = d.value?.inputs ?? []
  return [...list.filter((i) => i.camera), ...list.filter((i) => i.number === 0)]
})

function label(i: AtemInput) {
  const cam = i.camera && props.cameras.find((c) => c.slug === i.camera)
  return cam ? cam.name : i.name || String(i.number)
}

// Auto transition length, in frames (what the switcher counts in), with the
// approximate seconds shown when the video mode's frame rate is known.
const rateInput = ref('')
watch(
  () => d.value?.mix_rate,
  (rate) => {
    if (rate) rateInput.value = String(rate)
  },
  { immediate: true },
)
const rateFrames = computed(() => {
  const v = Number(rateInput.value)
  return String(rateInput.value).trim() && Number.isInteger(v) ? v : 0
})
const rateValid = computed(() => rateFrames.value >= 1 && rateFrames.value <= 250)
const rateSeconds = computed(() => {
  const fps = d.value?.frame_rate ?? 0
  return fps ? `${+(rateFrames.value / fps).toFixed(2)}s` : ''
})
const saveRate = () => rateValid.value && cmd.run((id) => atemMixRate(id, rateFrames.value))

// A button click clears the p note too.
const run = (fn: Parameters<typeof cmd.run>[0]) => {
  note.value = ''
  return cmd.run(fn)
}

const solidProgram =
  'border-destructive bg-destructive text-white hover:bg-destructive hover:text-white dark:border-destructive dark:bg-destructive dark:hover:bg-destructive'
const solidPreview =
  'border-success bg-success text-white hover:bg-success hover:text-white dark:border-success dark:bg-success dark:hover:bg-success'
</script>

<template>
  <Card>
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="text-sm font-semibold">Switcher <span class="muted font-normal">· {{ switcherName }}</span></h3>
      <span v-if="d?.connected" class="muted text-xs">{{ d.product }}</span>
      <span v-else-if="d" class="error text-xs">Not connected to {{ d.address }}</span>
      <div class="ml-auto flex items-center gap-1">
        <RateSelect v-model="atemRate" label="Switcher Auto-Refresh Rate" />
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh Switcher Status"
          title="Refresh Switcher Status"
          :disabled="atem.isFetching.value"
          @click="atem.refetch()"
        >
          <RefreshCw :class="{ 'animate-spin': atem.isFetching.value }" />
        </Button>
        <RouterLink
          :to="`/atem/${switcherId}`"
          class="muted px-1 hover:text-foreground"
          aria-label="ATEM Settings"
          title="ATEM Settings"
        >
          <Settings class="size-4" />
        </RouterLink>
      </div>
    </div>

    <p v-if="d?.connected && !inputs.some((i) => i.camera)" class="muted text-sm">
      No cameras are on this switcher's inputs.
      <RouterLink :to="`/atem/${switcherId}`" class="link">Set them on the switcher's page</RouterLink>.
    </p>
    <template v-if="d?.connected">
      <div v-if="inputs.length" class="grid grid-cols-[4.5rem_1fr] items-center gap-x-3 gap-y-2">
        <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Live</span>
        <div class="flex flex-wrap gap-1.5">
          <Button
            v-for="i in inputs"
            :key="i.number"
            size="sm"
            variant="outline"
            :class="i.number === d.program && solidProgram"
            :disabled="cmd.busy.value"
            :title="`${i.number}: ${i.name} — take live now`"
            @click="run((id) => atemProgram(id, i.number))"
          >
            {{ label(i) }}
          </Button>
        </div>
        <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Preview</span>
        <div class="flex flex-wrap gap-1.5">
          <Button
            v-for="i in inputs"
            :key="i.number"
            size="sm"
            variant="outline"
            :class="i.number === d.preview && solidPreview"
            :disabled="cmd.busy.value"
            :title="`${i.number}: ${i.name} — put on preview (p for the active camera)`"
            @click="run((id) => atemPreview(id, i.number))"
          >
            {{ label(i) }}
          </Button>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="outline" :disabled="cmd.busy.value" title="Key: c" @click="run(atemCut)">Cut</Button>
        <Button variant="outline" :disabled="cmd.busy.value || d.in_transition" title="Key: a" @click="run(atemAuto)">
          Auto
        </Button>
        <span v-if="d.in_transition" class="h-1.5 w-32 overflow-hidden rounded-full bg-muted">
          <span class="block h-full bg-primary" :style="{ width: `${d.position / 100}%` }" />
        </span>
        <form class="ml-auto flex items-center gap-1.5" @submit.prevent="saveRate">
          <label for="atem-mix-rate" class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            Frames
          </label>
          <Input
            id="atem-mix-rate"
            v-model="rateInput"
            type="number"
            min="1"
            max="250"
            step="1"
            class="w-20"
            :class="!rateValid && 'border-destructive'"
            title="Auto transition length, in frames"
          />
          <span v-if="!rateValid" class="error text-xs">1–250</span>
          <span v-else-if="rateSeconds" class="muted text-xs">≈ {{ rateSeconds }}</span>
          <Button
            type="submit"
            variant="outline"
            :disabled="!rateValid || cmd.busy.value || rateFrames === d.mix_rate"
          >
            Save
          </Button>
        </form>
      </div>
      <p v-if="note" class="error text-xs">{{ note }}</p>
    </template>

    <div v-if="cmd.error.value" class="flex items-start gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm">
      <MutationError :error="cmd.error.value" fallback="Switcher command failed." class="flex-1" />
      <button type="button" class="muted hover:text-foreground" aria-label="Dismiss" @click="cmd.clearError">✕</button>
    </div>
  </Card>
</template>
