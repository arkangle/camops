<script setup lang="ts">
import { computed, toRef } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useDocumentVisibility } from '@vueuse/core'
import { useRouteTab } from '@arkangle/govue-web'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Switch } from '@arkangle/govue-web/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@arkangle/govue-web/ui/tabs'
import TallyBadge from '@/components/TallyBadge.vue'
import StatusCard from '@/components/StatusCard.vue'
import PanTiltPanel from '@/components/PanTiltPanel.vue'
import ZoomFocusPanel from '@/components/ZoomFocusPanel.vue'
import PresetsPanel from '@/components/PresetsPanel.vue'
import ImagePanel from '@/components/ImagePanel.vue'
import PlusMinusSelect from '@/components/PlusMinusSelect.vue'
import AdvancedPanel from '@/components/AdvancedPanel.vue'
import { cameraApi, getCamera } from '@/lib/api'
import { statusKey, useCommand } from '@/lib/useCommand'
import { usePtzKeys } from '@/lib/usePtzKeys'
import { cameraPresetActions, usePresetKeys } from '@/lib/usePresetKeys'
import { statusRate } from '@/lib/statusRate'

const props = defineProps<{ slug: string }>()
const slug = toRef(props, 'slug')

const api = computed(() => cameraApi(slug.value))
const cmd = useCommand(slug, api)
// Arrows pan/tilt and -/+ drive the chosen setting (zoom by default) on every tab.
usePtzKeys(slug, api, cmd)
// Keypad 1–9 recall (tap) or store (hold 2s) a preset.
usePresetKeys(slug, cameraPresetActions(api, cmd))

const camera = useQuery({ queryKey: computed(() => ['camera', slug.value]), queryFn: () => getCamera(slug.value) })

// Poll live state at the user's chosen rate, only while the page is visible.
// vue-query never overlaps two polls.
const visible = useDocumentVisibility()
const status = useQuery({
  queryKey: computed(() => statusKey(slug.value)),
  queryFn: () => api.value.status(),
  refetchInterval: computed(() =>
    visible.value === 'visible' && statusRate.value > 0 ? statusRate.value : false,
  ),
})

const tabs = ['ptz', 'presets', 'image', 'advanced'] as const
const tab = useRouteTab(tabs, 'ptz')

const power = computed(() => status.data.value?.power)
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader>
      <template #title>
        <span class="inline-flex items-center gap-2">
          {{ camera.data.value?.name ?? slug }}
          <TallyBadge :slug="slug" />
        </span>
      </template>
      <template #subtitle>
        <span class="font-mono">
          {{ slug }}<template v-if="camera.data.value">
            · {{ camera.data.value.host }}:{{ camera.data.value.port }} · {{ camera.data.value.framing }} · addr
            {{ camera.data.value.address }}</template>
        </span>
      </template>
      <template #actions>
        <PlusMinusSelect class="mr-2" />
        <label class="mr-2 flex items-center gap-2 text-sm font-medium">
          Power
          <Switch
            :model-value="power === 'on'"
            :disabled="!power"
            @update:model-value="(on: boolean) => cmd.run(() => api.setPower(on ? 'on' : 'off'), { refresh: 'full' })"
          />
        </label>
        <IconButton label="Edit Camera" icon="edit" :to="`/cameras/${slug}/edit`" />
        <IconButton label="Back to Cameras" icon="back" to="/cameras" />
      </template>
    </PageHeader>

    <MutationError :error="camera.error.value" fallback="Could not load the camera." />

    <div class="grid items-start gap-6 lg:grid-cols-[1fr_18rem]">
      <div class="flex min-w-0 flex-col gap-4">
        <div v-if="cmd.error.value" class="flex items-start gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm">
          <MutationError :error="cmd.error.value" fallback="Command failed." class="flex-1" />
          <button type="button" class="muted hover:text-foreground" aria-label="Dismiss" @click="cmd.clearError">✕</button>
        </div>

        <Tabs v-model="tab">
          <TabsList>
            <TabsTrigger value="ptz">PTZ</TabsTrigger>
            <TabsTrigger value="presets">Presets</TabsTrigger>
            <TabsTrigger value="image">Image</TabsTrigger>
            <TabsTrigger value="advanced">Advanced</TabsTrigger>
          </TabsList>
          <TabsContent value="ptz" class="flex flex-col gap-4">
            <PanTiltPanel :api="api" :cmd="cmd" :status="status.data.value" />
            <ZoomFocusPanel :api="api" :cmd="cmd" :status="status.data.value" />
          </TabsContent>
          <TabsContent value="presets" class="flex flex-col gap-4">
            <PresetsPanel :slug="slug" :api="api" :cmd="cmd" />
          </TabsContent>
          <TabsContent value="image">
            <ImagePanel :api="api" :cmd="cmd" :status="status.data.value" />
          </TabsContent>
          <TabsContent value="advanced" class="flex flex-col gap-4">
            <AdvancedPanel :api="api" :cmd="cmd" />
          </TabsContent>
        </Tabs>
      </div>

      <StatusCard
        class="lg:sticky lg:top-20"
        :status="status.data.value"
        :error="status.error.value"
        :fetching="status.isFetching.value"
        :updated-at="status.dataUpdatedAt.value"
        @refresh="status.refetch()"
      />
    </div>
  </div>
</template>
