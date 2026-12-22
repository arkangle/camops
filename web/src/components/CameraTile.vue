<script setup lang="ts">
import { computed, toRef } from 'vue'
import { errorMessage } from '@arkangle/govue-web'
import TallyBadge from './TallyBadge.vue'
import { usePresets, usePtzf } from '@/lib/usePtzf'
import { keyLabel } from '@/lib/cameraKeys'
import { ZOOM_MAX, type Camera } from '@/types'

// shortcut: the key that selects the camera on the broadcast page, or null.
const props = defineProps<{ camera: Camera; shortcut: string | null; active: boolean }>()
defineEmits<{ select: []; 'recall-preset': [n: number] }>()

const slug = toRef(() => props.camera.slug)
const live = usePtzf(slug)
const presets = usePresets(slug)

const s = computed(() => live.data.value)
const zoomPct = computed(() => (s.value?.zoom == null ? null : Math.round((s.value.zoom / ZOOM_MAX) * 100)))
const show = (v: number | string | null | undefined) => (v == null ? '—' : String(v))

// Keep the tile compact: show the first few set presets.
const MAX_CHIPS = 10
const chips = computed(() => (presets.data.value ?? []).slice(0, MAX_CHIPS))
const more = computed(() => Math.max(0, (presets.data.value?.length ?? 0) - MAX_CHIPS))
</script>

<template>
  <div
    role="button"
    tabindex="0"
    class="flex cursor-pointer flex-col gap-2 rounded-lg border bg-card p-3 text-card-foreground transition-shadow outline-none select-none hover:bg-accent/40 focus-visible:ring-3 focus-visible:ring-ring/50"
    :class="active ? 'border-primary ring-2 ring-primary' : ''"
    :aria-pressed="active"
    @click="$emit('select')"
    @keydown.enter.prevent="$emit('select')"
    @keydown.space.prevent="$emit('select')"
  >
    <div class="flex items-center gap-2">
      <span
        v-if="shortcut"
        class="num flex h-5 min-w-5 items-center justify-center rounded px-1 text-xs"
        :class="active ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground'"
        :title="`Press ${keyLabel(shortcut)} to select`"
      >
        {{ keyLabel(shortcut) }}
      </span>
      <span class="min-w-0 flex-1 truncate font-medium">{{ camera.name }}</span>
      <TallyBadge :slug="camera.slug" />
      <span
        class="size-2 shrink-0 rounded-full transition-colors"
        :class="live.error.value ? 'bg-destructive' : live.isFetching.value ? 'bg-primary' : 'bg-muted'"
      />
    </div>

    <p v-if="live.error.value && !s" class="error text-xs">{{ errorMessage(live.error.value, 'Unreachable.') }}</p>
    <dl v-else class="grid grid-cols-[auto_1fr] gap-x-3 text-xs">
      <dt class="muted">Pan / Tilt</dt>
      <dd class="num">{{ show(s?.pan) }} / {{ show(s?.tilt) }}</dd>
      <dt class="muted">Zoom</dt>
      <dd class="flex items-center gap-2">
        <span class="num w-9">{{ zoomPct == null ? '—' : `${zoomPct}%` }}</span>
        <span class="h-1 flex-1 rounded-full bg-muted">
          <span class="block h-1 rounded-full bg-primary" :style="{ width: `${zoomPct ?? 0}%` }" />
        </span>
      </dd>
      <dt class="muted">Focus</dt>
      <dd class="num">{{ show(s?.focus_mode) }}<template v-if="s?.focus != null"> · {{ s.focus }}</template></dd>
      <dt class="muted">Exposure</dt>
      <dd class="text-right">{{ show(s?.ae_mode) }}</dd>
      <dt class="muted">White Balance</dt>
      <dd class="text-right">{{ show(s?.wb_mode) }}</dd>
    </dl>
    <p v-if="live.error.value && s" class="error truncate text-xs" :title="errorMessage(live.error.value, '')">
      Last read failed
    </p>

    <div v-if="chips.length" class="flex flex-wrap items-center gap-1">
      <button
        v-for="p in chips"
        :key="p.number"
        type="button"
        class="num rounded border px-1.5 text-xs leading-5 hover:border-success hover:text-success"
        :title="`Recall preset ${p.number} on ${camera.name}`"
        @click.stop="$emit('recall-preset', p.number)"
      >
        {{ p.number }}
      </button>
      <span v-if="more" class="muted text-xs">+{{ more }}</span>
    </div>
  </div>
</template>
