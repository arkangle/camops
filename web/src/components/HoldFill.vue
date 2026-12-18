<script setup lang="ts">
// Blue sweep across a button while it is held for a long press. The button
// needs `relative overflow-hidden`, and its label a `relative` wrapper to sit on top.
import { LONG_PRESS_MS, LONG_PRESS_SHOW_MS } from '@/lib/useLongPress'
</script>

<template>
  <span
    class="hold-fill absolute inset-0 bg-info/50"
    :style="{ animationDuration: `${LONG_PRESS_MS - LONG_PRESS_SHOW_MS}ms` }"
    aria-hidden="true"
  />
</template>

<style scoped>
.hold-fill {
  transform-origin: left;
  animation: hold-fill linear forwards; /* duration set inline */
}
@keyframes hold-fill {
  from { transform: scaleX(0); }
  to { transform: scaleX(1); }
}
</style>
