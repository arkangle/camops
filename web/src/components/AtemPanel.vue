<script setup lang="ts">
// The ATEM switcher: a Program row (click: straight to live), a Preview row
// (click: select preview), Cut and Auto. Only inputs with a camera assigned
// are shown, labelled with the camera's name, plus Black.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { RefreshCw, Settings } from '@lucide/vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import RateSelect from '@/components/RateSelect.vue'
import { atemRate } from '@/lib/statusRate'
import { atemAuto, atemCut, atemPreview, atemProgram } from '@/lib/api'
import { useAtem, useAtemCommand } from '@/lib/useAtem'
import type { AtemInput, Camera } from '@/types'

const props = defineProps<{ cameras: Camera[] }>()

const atem = useAtem()
const cmd = useAtemCommand()
const d = computed(() => atem.data.value)

// Inputs a camera is assigned to (ATEM input on the camera's edit page), then
// Black (input 0) last.
const inputs = computed(() => {
  const list = d.value?.inputs ?? []
  return [...list.filter((i) => i.camera), ...list.filter((i) => i.number === 0)]
})

function label(i: AtemInput) {
  const cam = i.camera && props.cameras.find((c) => c.slug === i.camera)
  return cam ? cam.name : i.name || String(i.number)
}

const solidProgram =
  'border-destructive bg-destructive text-white hover:bg-destructive hover:text-white dark:border-destructive dark:bg-destructive dark:hover:bg-destructive'
const solidPreview =
  'border-success bg-success text-white hover:bg-success hover:text-white dark:border-success dark:bg-success dark:hover:bg-success'
</script>

<template>
  <Card>
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="text-sm font-semibold">Switcher</h3>
      <span v-if="d?.connected" class="muted text-xs">{{ d.product }}</span>
      <span v-else-if="d?.configured" class="error text-xs">Not connected to {{ d.address }}</span>
      <span v-else-if="d" class="muted text-xs">
        No ATEM switcher set up. <RouterLink to="/atem" class="link">Set it up</RouterLink>
      </span>
      <div class="ml-auto flex items-center gap-1">
        <RateSelect v-model="atemRate" label="Switcher auto-refresh rate" />
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh switcher status"
          title="Refresh switcher status"
          :disabled="atem.isFetching.value"
          @click="atem.refetch()"
        >
          <RefreshCw :class="{ 'animate-spin': atem.isFetching.value }" />
        </Button>
        <RouterLink
          to="/atem"
          class="muted px-1 hover:text-foreground"
          aria-label="ATEM settings"
          title="ATEM settings"
        >
          <Settings class="size-4" />
        </RouterLink>
      </div>
    </div>

    <p v-if="d?.connected && !inputs.some((i) => i.camera)" class="muted text-sm">
      No cameras are on switcher inputs. Set <strong>ATEM input</strong> on a camera's edit page.
    </p>
    <template v-if="d?.connected">
      <div v-if="inputs.length" class="grid grid-cols-[4.5rem_1fr] items-center gap-x-3 gap-y-2">
        <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Program</span>
        <div class="flex flex-wrap gap-1.5">
          <Button
            v-for="i in inputs"
            :key="i.number"
            size="sm"
            variant="outline"
            :class="i.number === d.program && solidProgram"
            :disabled="cmd.busy.value"
            :title="`${i.number}: ${i.name} — take live now`"
            @click="cmd.run(() => atemProgram(i.number))"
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
            :title="`${i.number}: ${i.name} — put on preview`"
            @click="cmd.run(() => atemPreview(i.number))"
          >
            {{ label(i) }}
          </Button>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="outline" :disabled="cmd.busy.value" @click="cmd.run(atemCut)">Cut</Button>
        <Button variant="outline" :disabled="cmd.busy.value || d.in_transition" @click="cmd.run(atemAuto)">
          Auto
        </Button>
        <span v-if="d.in_transition" class="h-1.5 w-32 overflow-hidden rounded-full bg-muted">
          <span class="block h-full bg-primary" :style="{ width: `${d.position / 100}%` }" />
        </span>
        <span class="muted text-xs">Program row takes an input live at once; Cut and Auto swap in the preview.</span>
      </div>
    </template>

    <div v-if="cmd.error.value" class="flex items-start gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm">
      <MutationError :error="cmd.error.value" fallback="Switcher command failed." class="flex-1" />
      <button type="button" class="muted hover:text-foreground" aria-label="Dismiss" @click="cmd.clearError">✕</button>
    </div>
  </Card>
</template>
