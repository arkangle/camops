<script setup lang="ts">
import { computed } from 'vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Badge } from '@arkangle/govue-web/ui/badge'
import { Button } from '@arkangle/govue-web/ui/button'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { RefreshCw } from '@lucide/vue'
import { statusRate, statusRates } from '@/lib/statusRate'
import { errorMessage } from '@arkangle/govue-web'
import type { Status } from '@/types'
import { ZOOM_MAX } from '@/types'

const props = defineProps<{ status?: Status; error: unknown; fetching: boolean; updatedAt: number }>()
defineEmits<{ refresh: [] }>()

// NativeSelect hands back the option value as a string.
const rate = computed({
  get: () => String(statusRate.value),
  set: (v: string) => (statusRate.value = Number(v)),
})

const updated = computed(() => (props.updatedAt ? new Date(props.updatedAt).toLocaleTimeString() : ''))

const show = (v: string | number | null | undefined) => (v === null || v === undefined ? '—' : String(v))

const rows = computed(() => {
  const s = props.status
  if (!s) return []
  return [
    ['Zoom', s.zoom === null ? '—' : `${s.zoom} (${Math.round((s.zoom / ZOOM_MAX) * 100)}%)`],
    ['Focus', `${show(s.focus_mode)} · ${show(s.focus)}`],
    ['Pan / tilt', `${show(s.pan)} / ${show(s.tilt)}`],
    ['Exposure', show(s.ae_mode)],
    ['White balance', show(s.wb_mode)],
    ['Mirror / flip', `${show(s.mirror)} / ${show(s.flip)}`],
  ]
})
</script>

<template>
  <Card class="gap-3">
    <div class="flex items-center gap-2">
      <h3 class="text-sm font-semibold">Live status</h3>
      <Badge v-if="status?.power === 'on'" variant="success">on</Badge>
      <Badge v-else-if="status?.power === 'off'" variant="warning">standby</Badge>
      <div class="ml-auto flex items-center gap-1">
        <!-- NativeSelect fills its parent's width, so the wrapper sets it. -->
        <div class="w-20 shrink-0">
          <NativeSelect v-model="rate" class="h-8 text-xs" aria-label="Auto-refresh rate" title="Auto-refresh rate">
            <option v-for="r in statusRates" :key="r.ms" :value="String(r.ms)">{{ r.label }}</option>
          </NativeSelect>
        </div>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh now"
          title="Refresh now"
          :disabled="fetching"
          @click="$emit('refresh')"
        >
          <RefreshCw :class="{ 'animate-spin': fetching }" />
        </Button>
      </div>
    </div>
    <p class="muted text-xs">
      <template v-if="updated">Updated {{ updated }}</template>
      <template v-if="statusRate === 0"> · auto-refresh off</template>
    </p>
    <p v-if="error" class="error text-sm">{{ errorMessage(error, 'Camera unreachable.') }}</p>
    <dl v-if="status" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
      <template v-for="[label, value] in rows" :key="label">
        <dt class="muted">{{ label }}</dt>
        <dd class="num">{{ value }}</dd>
      </template>
    </dl>
    <p v-else-if="!error" class="muted text-sm">Reading…</p>
    <ul v-if="status?.unavailable" class="muted text-xs">
      <li v-for="(why, what) in status.unavailable" :key="what">{{ what }}: {{ why }}</li>
    </ul>
  </Card>
</template>
