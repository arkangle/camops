<script setup lang="ts">
// LIVE (on program) / PVW (on preview) for a camera, from the ATEM switcher.
import { toRef } from 'vue'
import { useTally } from '@/lib/useAtem'

const props = defineProps<{ slug: string }>()
const tally = useTally(toRef(() => props.slug))
</script>

<template>
  <span
    v-if="tally"
    class="shrink-0 rounded px-1.5 py-0.5 text-[0.65rem] leading-none font-bold tracking-wide text-white"
    :class="tally === 'program' ? 'bg-destructive' : 'bg-success'"
    :title="tally === 'program' ? 'On program (live) on the ATEM' : 'On preview on the ATEM'"
  >
    {{ tally === 'program' ? 'LIVE' : 'PVW' }}
  </span>
</template>
