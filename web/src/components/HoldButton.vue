<script setup lang="ts">
// A button that runs while pressed; the parent wires the pointer handlers from useHold.
defineProps<{ label: string; disabled?: boolean }>()
</script>

<template>
  <button
    type="button"
    :aria-label="label"
    :title="label"
    :disabled="disabled"
    class="inline-flex touch-none items-center justify-center rounded-md border bg-background shadow-xs transition-colors select-none hover:bg-accent active:bg-primary active:text-primary-foreground disabled:pointer-events-none disabled:opacity-50 dark:bg-input/30"
  >
    <slot>{{ label }}</slot>
  </button>
</template>
