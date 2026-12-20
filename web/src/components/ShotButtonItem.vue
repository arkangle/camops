<script setup lang="ts">
// One broadcast button: in play mode a click-or-hold button, in edit mode a
// tile with move / edit / delete. Used by both camera columns and scenes.
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, Pencil, Trash2 } from '@lucide/vue'
import { Button } from '@arkangle/govue-web/ui/button'
import HoldFill from './HoldFill.vue'
import { selectedClass, type LastAction } from '@/lib/buttonStyles'
import type { BroadcastButton } from '@/types'

defineProps<{
  button: BroadcastButton
  editing: boolean
  /** How this button became the current shot of its group, or null. */
  selected: LastAction | null
  busy: boolean
  holding: boolean
  /** Click/hold handlers from useLongPress().bind. */
  handlers: Record<string, unknown>
  /** Show which cameras it moves (scenes); columns already say. */
  chips: boolean
  camName: (slug: string) => string
  vertical: boolean
  canPrev: boolean
  canNext: boolean
}>()
defineEmits<{ edit: []; remove: []; move: [by: number] }>()
</script>

<template>
  <Button
    v-if="!editing"
    :variant="selected ? 'default' : 'outline'"
    class="relative h-auto min-h-12 w-full touch-none flex-col items-stretch gap-1 overflow-hidden py-2 whitespace-normal select-none"
    :class="selected && selectedClass[selected]"
    :disabled="busy"
    :title="button.shots.map((s) => `${camName(s.camera)}: ${s.preset != null ? `preset ${s.preset}` : 'position'}`).join('\n')"
    v-bind="handlers"
  >
    <HoldFill v-if="holding" />
    <!-- A column button tied to a camera preset: its number in the corner. -->
    <span
      v-if="!chips && button.shots[0]?.preset != null"
      class="pointer-events-none absolute top-1 right-1 rounded border border-current/30 px-1 text-[0.65rem] leading-4 font-normal opacity-80"
    >
      {{ button.shots[0].preset }}
    </span>
    <!-- Padding on both sides keeps the name centred and clear of the badge. -->
    <span
      class="relative text-base font-semibold"
      :class="!chips && button.shots[0]?.preset != null && 'px-7'"
    >{{ button.name }}</span>
    <span v-if="chips" class="relative flex flex-wrap justify-center gap-1">
      <span
        v-for="s in button.shots"
        :key="s.camera"
        class="rounded border border-current/30 px-1 text-[0.65rem] leading-4 font-normal opacity-80"
      >
        {{ camName(s.camera) }}
      </span>
    </span>
  </Button>

  <div v-else class="flex min-h-12 flex-col gap-1 rounded-md border border-dashed p-2">
    <span class="truncate text-sm font-semibold">{{ button.name }}</span>
    <span v-if="chips" class="muted truncate text-xs">{{ button.shots.map((s) => camName(s.camera)).join(', ') }}</span>
    <div class="mt-auto flex gap-1">
      <Button size="icon-xs" variant="ghost" :aria-label="vertical ? 'Move Up' : 'Move Left'" :disabled="!canPrev" @click="$emit('move', -1)">
        <ArrowUp v-if="vertical" />
        <ArrowLeft v-else />
      </Button>
      <Button size="icon-xs" variant="ghost" :aria-label="vertical ? 'Move Down' : 'Move Right'" :disabled="!canNext" @click="$emit('move', 1)">
        <ArrowDown v-if="vertical" />
        <ArrowRight v-else />
      </Button>
      <Button size="icon-xs" variant="ghost" class="ml-auto" aria-label="Edit" @click="$emit('edit')">
        <Pencil />
      </Button>
      <Button size="icon-xs" variant="ghost" class="text-destructive" aria-label="Delete" @click="$emit('remove')">
        <Trash2 />
      </Button>
    </div>
  </div>
</template>
