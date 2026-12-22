<script setup lang="ts">
import { RouterView } from 'vue-router'
import AppShell, { type NavLink } from '@arkangle/govue-web/components/AppShell.vue'
import { usePreferencesSync } from '@/lib/preferences'

// Saved speeds and preset count, for every page.
usePreferencesSync()

const links: NavLink[] = [
  { to: '/cameras', label: 'Cameras' },
  { to: '/atem', label: 'Switchers' },
  { to: '/broadcasts', label: 'Broadcasts' },
  { to: '/settings', label: 'Settings' },
  { to: '/help', label: 'Help' },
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
