<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Minus, Plus, RotateCcw } from '@lucide/vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { Switch } from '@arkangle/govue-web/ui/switch'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'
import { settingStepped } from '@/lib/plusMinus'
import { aeModes, settingNames, wbModes, type AEMode, type SettingName, type Status, type WBMode } from '@/types'

// stacked: one column of cards, for a narrow space (the broadcast's right column).
// locked: Protect? on the live camera; every control but Re-read is disabled.
const props = defineProps<{ api: CameraApi; cmd: Command; status?: Status; stacked?: boolean; locked?: boolean }>()

const onOff = (b: boolean) => (b ? 'on' : 'off')

// Backlight is not in /status; read it once.
const backlight = ref<boolean | null>(null)
async function loadBacklight() {
  const r = await props.cmd.run(() => props.api.getBacklight(), { refresh: false })
  if (r) backlight.value = r.state === 'on'
}
async function setBacklight(on: boolean) {
  backlight.value = on
  await props.cmd.run(() => props.api.setBacklight(onOff(on)), { refresh: false })
  await loadBacklight()
}

// ---- settings: values are read on demand (each is a camera round trip).
const settingInfo: Record<SettingName, string> = {
  iris: 'manual / iris priority',
  shutter: 'manual / shutter priority',
  gain: 'manual',
  bright: 'bright mode',
  expcomp: 'not manual; takes effect with exposure compensation on',
  rgain: 'manual white balance',
  bgain: 'manual white balance',
}
const values = reactive<Record<string, number | null>>({})
const drafts = reactive<Record<string, string>>({})
const unread = reactive<Record<string, string>>({})

async function read(name: SettingName) {
  try {
    const r = await props.api.getSetting(name)
    values[name] = r.value
    drafts[name] = String(r.value)
    delete unread[name]
  } catch (err) {
    values[name] = null
    unread[name] = err instanceof Error ? err.message : 'unavailable'
  }
}
const readAll = () => Promise.all(settingNames.map(read))

async function step(name: SettingName, op: 'up' | 'down' | 'reset') {
  await props.cmd.run(() => props.api.stepSetting(name, op), { refresh: false })
  await read(name)
}
async function setValue(name: SettingName) {
  const v = Number(drafts[name])
  if (!Number.isInteger(v) || v < 0 || v > 255) return
  await props.cmd.run(() => props.api.setSetting(name, v), { refresh: false })
  await read(name)
}

// A -/+ key step on this camera (see usePtzKeys): show the new value.
settingStepped.on(({ api, name }) => {
  if (api === props.api) read(name)
})

onMounted(() => {
  loadBacklight()
  readAll()
})
</script>

<template>
  <div class="grid gap-4" :class="!stacked && 'md:grid-cols-2'">
    <Card>
      <h3 class="text-sm font-semibold">Exposure</h3>
      <fieldset :disabled="locked" class="contents">
      <label class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Mode</span>
        <NativeSelect
          :model-value="status?.ae_mode ?? ''"
          @update:model-value="(v) => cmd.run(() => api.setExposureMode(v as AEMode), { refresh: ['ae'] })"
        >
          <option v-if="!status?.ae_mode" value="" disabled>—</option>
          <option v-for="m in aeModes" :key="m" :value="m">{{ m }}</option>
        </NativeSelect>
      </label>
      <label class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Backlight</span>
        <Switch :model-value="backlight ?? false" :disabled="backlight === null" @update:model-value="setBacklight" />
      </label>
      <div class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Exp. Compensation</span>
        <Button size="sm" variant="outline" @click="cmd.run(() => api.setExposureComp('on'), { refresh: false })">On</Button>
        <Button size="sm" variant="outline" @click="cmd.run(() => api.setExposureComp('off'), { refresh: false })">Off</Button>
      </div>
      </fieldset>
    </Card>

    <Card>
      <h3 class="text-sm font-semibold">White Balance &amp; Image</h3>
      <fieldset :disabled="locked" class="contents">
      <label class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">White Balance</span>
        <NativeSelect
          :model-value="status?.wb_mode ?? ''"
          @update:model-value="(v) => cmd.run(() => api.setWBMode(v as WBMode), { refresh: ['wb'] })"
        >
          <option v-if="!status?.wb_mode" value="" disabled>—</option>
          <option v-for="m in wbModes" :key="m" :value="m">{{ m }}</option>
        </NativeSelect>
      </label>
      <div class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Calibrate</span>
        <Button size="sm" variant="outline" @click="cmd.run(() => api.wbOnePush(), { refresh: false })">One-Push WB</Button>
      </div>
      <label class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Mirror</span>
        <Switch
          :model-value="status?.mirror === 'on'"
          :disabled="!status?.mirror"
          @update:model-value="(v: boolean) => cmd.run(() => api.setMirror(onOff(v)), { refresh: ['mirror'] })"
        />
      </label>
      <label class="flex items-center gap-3 text-sm">
        <span class="w-32 font-medium">Flip</span>
        <Switch
          :model-value="status?.flip === 'on'"
          :disabled="!status?.flip"
          @update:model-value="(v: boolean) => cmd.run(() => api.setFlip(onOff(v)), { refresh: ['flip'] })"
        />
      </label>
      </fieldset>
    </Card>

    <Card :class="!stacked && 'md:col-span-2'">
      <div class="flex items-center">
        <h3 class="text-sm font-semibold">Settings</h3>
        <Button size="sm" variant="ghost" class="ml-auto" @click="readAll">Re-read</Button>
      </div>
      <fieldset :disabled="locked" class="flex min-w-0 flex-col divide-y text-sm">
        <div v-for="name in settingNames" :key="name" class="flex flex-wrap items-center gap-2 py-2">
          <div class="w-40">
            <div class="font-medium">{{ name }}</div>
            <div class="muted text-xs">{{ settingInfo[name] }}</div>
          </div>
          <span class="num w-12 text-right">{{ values[name] ?? '—' }}</span>
          <Button size="icon-sm" variant="outline" :aria-label="`${name} down`" @click="step(name, 'down')">
            <Minus />
          </Button>
          <Button size="icon-sm" variant="outline" :aria-label="`${name} up`" @click="step(name, 'up')">
            <Plus />
          </Button>
          <form class="flex items-center gap-2" @submit.prevent="setValue(name)">
            <Input v-model="drafts[name]" type="number" min="0" max="255" class="w-20" :aria-label="`${name} value`" />
            <Button type="submit" size="sm" variant="outline">Set</Button>
          </form>
          <Button size="icon-sm" variant="ghost" :aria-label="`Reset ${name}`" title="Reset" @click="step(name, 'reset')">
            <RotateCcw />
          </Button>
          <span v-if="unread[name]" class="muted basis-full text-xs">{{ unread[name] }}</span>
        </div>
      </fieldset>
    </Card>
  </div>
</template>
