<script setup lang="ts">
import { ref } from 'vue'
import { onKeyStroke } from '@vueuse/core'
import {
  ArrowDown,
  ArrowDownLeft,
  ArrowDownRight,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowUpLeft,
  ArrowUpRight,
  House,
} from '@lucide/vue'
import { confirm } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import FormField from '@arkangle/govue-web/components/FormField.vue'
import HoldButton from './HoldButton.vue'
import { useHold } from '@/lib/useHold'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import type { Direction, Status } from '@/types'

const props = defineProps<{ api: CameraApi; cmd: Command; status?: Status }>()

const panSpeed = ref(12)
const tiltSpeed = ref(10)

const hold = useHold(() => props.cmd.run(() => props.api.panTiltStop(), { refresh: ['pantilt'] }))
const move = (d: Direction) => () =>
  props.cmd.run(() => props.api.panTiltMove(d, panSpeed.value, tiltSpeed.value), { refresh: false })

const pad: ({ dir: Direction; icon: unknown } | 'home')[] = [
  { dir: 'up-left', icon: ArrowUpLeft },
  { dir: 'up', icon: ArrowUp },
  { dir: 'up-right', icon: ArrowUpRight },
  { dir: 'left', icon: ArrowLeft },
  'home',
  { dir: 'right', icon: ArrowRight },
  { dir: 'down-left', icon: ArrowDownLeft },
  { dir: 'down', icon: ArrowDown },
  { dir: 'down-right', icon: ArrowDownRight },
]

// Arrow keys drive the head while held, unless typing in a field.
const keys: Record<string, Direction> = { ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' }
const typing = (e: KeyboardEvent) => (e.target as HTMLElement | null)?.closest('input, textarea, select, [role="tab"]') !== null
onKeyStroke(Object.keys(keys), (e) => {
  if (typing(e)) return
  e.preventDefault()
  if (!e.repeat) hold.press(move(keys[e.key]!))
}, { eventName: 'keydown' })
onKeyStroke(Object.keys(keys), (e) => !typing(e) && hold.release(), { eventName: 'keyup' })

const target = ref({ pan: '0', tilt: '0' })
function goto(relative: boolean) {
  const pan = Number(target.value.pan) || 0
  const tilt = Number(target.value.tilt) || 0
  props.cmd.run(() =>
    relative
      ? props.api.panTiltRelative(pan, tilt, panSpeed.value, tiltSpeed.value)
      : props.api.panTiltAbsolute(pan, tilt, panSpeed.value, tiltSpeed.value),
    { refresh: ['pantilt'] },
  )
}
function useCurrent() {
  if (props.status?.pan == null || props.status?.tilt == null) return
  target.value = { pan: String(props.status.pan), tilt: String(props.status.tilt) }
}

async function reset() {
  const ok = await confirm({
    title: 'Recalibrate pan/tilt?',
    description: 'The head sweeps its full range, then returns.',
    confirmLabel: 'Recalibrate',
  })
  if (ok) props.cmd.run(() => props.api.panTiltReset(), { refresh: ['pantilt'] })
}
</script>

<template>
  <Card>
    <h3 class="text-sm font-semibold">Pan / tilt</h3>
    <div class="flex flex-wrap items-start gap-6">
      <div class="grid grid-cols-3 gap-2">
        <template v-for="(cell, i) in pad" :key="i">
          <Button
            v-if="cell === 'home'"
            variant="outline"
            class="size-14"
            aria-label="Home"
            title="Home"
            @click="cmd.run(() => api.panTiltHome(), { refresh: ['pantilt'] })"
          >
            <House />
          </Button>
          <HoldButton v-else :label="cell.dir" class="size-14" v-bind="hold.handlers(move(cell.dir))">
            <component :is="cell.icon" class="size-5" />
          </HoldButton>
        </template>
      </div>
      <div class="flex min-w-48 flex-1 flex-col gap-3 text-sm">
        <label class="flex flex-col gap-1">
          <span class="font-medium">Pan speed <span class="num muted">{{ panSpeed }}</span></span>
          <input v-model.number="panSpeed" type="range" min="1" max="24" class="accent-primary" />
        </label>
        <label class="flex flex-col gap-1">
          <span class="font-medium">Tilt speed <span class="num muted">{{ tiltSpeed }}</span></span>
          <input v-model.number="tiltSpeed" type="range" min="1" max="20" class="accent-primary" />
        </label>
        <p class="muted text-xs">Hold an arrow (or the arrow keys) to move; release to stop.</p>
      </div>
    </div>

    <form class="flex flex-wrap items-end gap-2" @submit.prevent="goto(false)">
      <FormField label="Pan">
        <Input v-model="target.pan" type="number" min="-32768" max="32767" class="w-28" />
      </FormField>
      <FormField label="Tilt">
        <Input v-model="target.tilt" type="number" min="-32768" max="32767" class="w-28" />
      </FormField>
      <Button type="submit" variant="outline">Go to</Button>
      <Button type="button" variant="outline" @click="goto(true)">Move by</Button>
      <Button type="button" variant="ghost" :disabled="status?.pan == null" @click="useCurrent">Use current</Button>
      <Button type="button" variant="ghost" class="ml-auto" @click="reset">Recalibrate</Button>
    </form>
  </Card>
</template>
