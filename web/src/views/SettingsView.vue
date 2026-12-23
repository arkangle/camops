<script setup lang="ts">
// camops-wide settings, saved in the database as soon as they change.
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import SpeedPanel from '@/components/SpeedPanel.vue'
import { presetColumns, presetCount, presetCounts, usePreferencesSync, useSavePreferences } from '@/lib/preferences'
import type { PresetCount } from '@/types'

const prefs = usePreferencesSync()
const save = useSavePreferences()

function setPresetCount(n: PresetCount) {
  if (n === presetCount.value) return
  presetCount.value = n
  save.mutate(['preset_count'])
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="Settings" />

    <QueryState
      :data="prefs.data.value"
      :pending="prefs.isPending.value"
      :error="prefs.error.value"
      fallback="Could not load the settings."
    >
      <div class="grid items-start gap-4 lg:grid-cols-2">
        <SpeedPanel />

        <Card>
          <h3 class="text-sm font-semibold">Presets</h3>
          <div class="flex flex-wrap items-center gap-3 text-sm">
            <span class="font-medium">Preset buttons</span>
            <div class="flex gap-1" role="group" aria-label="Preset buttons">
              <Button
                v-for="n in presetCounts"
                :key="n"
                size="sm"
                :variant="presetCount === n ? 'default' : 'outline'"
                :aria-pressed="presetCount === n"
                @click="setPresetCount(n)"
              >
                {{ n }}
              </Button>
            </div>
            <span class="muted text-xs">{{ presetColumns(presetCount) }} across × {{ presetCount / presetColumns(presetCount) }} rows{{ presetCount === 9 ? ", laid out like the keypad (7 8 9 on top)" : "" }}</span>
          </div>
          <p class="muted text-xs">
            How many preset buttons the camera page's Recall grid shows, and the broadcast's camera columns when Presets? and
            Full? are both ticked. Presets stored above that number still show as their own buttons.
          </p>
          <MutationError :error="save.error.value" fallback="Could not save the preset count." />
        </Card>
      </div>
    </QueryState>
  </div>
</template>
