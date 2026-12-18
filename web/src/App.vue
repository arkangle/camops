<script setup lang="ts">
import { RouterView } from 'vue-router'
import AppShell from '@arkangle/govue-web/components/AppShell.vue'
</script>

<!-- No sign-in: AppShell shows its sign-out button and nav only when signed in,
     so the brand link (home = the camera list) is the navigation. -->
<template>
  <AppShell title="CamOps" home="/cameras">
    <template #brand>Cam<span class="text-primary">Ops</span></template>
    <RouterView />
  </AppShell>
</template>
