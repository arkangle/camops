<script setup lang="ts">
import { RouterView } from 'vue-router'
import AppShell, { type NavLink } from '@arkangle/govue-web/components/AppShell.vue'

const links: NavLink[] = [
  { to: '/cameras', label: 'Cameras' },
  { to: '/atem', label: 'Switchers' },
  { to: '/broadcasts', label: 'Broadcasts' },
]
</script>

<!-- No sign-in: AppShell shows its nav only when signed in, so pass signed-in
     and hide the Sign Out button. -->
<template>
  <AppShell title="CamOps" home="/cameras" :links="links" signed-in hide-sign-out>
    <template #brand>Cam<span class="text-primary">Ops</span></template>
    <RouterView />
  </AppShell>
</template>
