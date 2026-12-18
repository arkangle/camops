<script setup lang="ts">
// Where the ATEM switcher is, whether camops is connected, and which camera
// feeds each of its inputs (set on each camera's edit page).
import { computed, reactive, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import EntryForm from '@arkangle/govue-web/components/EntryForm.vue'
import FormField from '@arkangle/govue-web/components/FormField.vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Input } from '@arkangle/govue-web/ui/input'
import { Button } from '@arkangle/govue-web/ui/button'
import { RefreshCw } from '@lucide/vue'
import RateSelect from '@/components/RateSelect.vue'
import { atemRate } from '@/lib/statusRate'
import { getAtemSettings, listCameras, setAtemSettings } from '@/lib/api'
import { atemKey, useAtem } from '@/lib/useAtem'

const queryClient = useQueryClient()
const settings = useQuery({ queryKey: ['atem-settings'], queryFn: getAtemSettings })
const cameras = useQuery({ queryKey: ['cameras'], queryFn: listCameras })
const atem = useAtem()

const form = reactive({ host: '', port: '' })
watch(
  () => settings.data.value,
  (s) => s && Object.assign(form, { host: s.host, port: s.port === 9910 ? '' : String(s.port) }),
  { immediate: true },
)

const save = useMutation({
  mutationFn: () =>
    setAtemSettings({ host: form.host.trim(), port: String(form.port).trim() ? Number(form.port) : 0 }),
  onSuccess: (s) => {
    queryClient.setQueryData(['atem-settings'], s)
    queryClient.invalidateQueries({ queryKey: atemKey })
  },
})

const d = computed(() => atem.data.value)
const cameraName = (slug: string | null) => cameras.data.value?.find((c) => c.slug === slug)?.name
// Cameras given an input the switcher doesn't have.
const unmatched = computed(() =>
  (cameras.data.value ?? []).filter(
    (c) => c.atem_input && d.value?.connected && !d.value.inputs.some((i) => i.number === c.atem_input),
  ),
)
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="ATEM switcher">
      <template #subtitle>The switcher that decides which camera is live.</template>
    </PageHeader>

    <EntryForm
      submit-label="Save and connect"
      :pending="save.isPending.value"
      :error="save.error.value"
      error-fallback="Could not save the switcher settings."
      @submit="save.mutate()"
    >
      <div class="grid grid-cols-[1fr_8rem] gap-4">
        <FormField label="Host">
          <Input v-model="form.host" maxlength="253" placeholder="192.168.1.240" class="font-mono" />
          <span class="muted text-xs">Hostname or IP address; leave blank for no switcher.</span>
        </FormField>
        <FormField label="Port">
          <Input v-model="form.port" type="number" min="1" max="65535" placeholder="9910" />
        </FormField>
      </div>
    </EntryForm>

    <Card>
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-sm font-semibold">Connection</h3>
        <span
          class="size-2 rounded-full"
          :class="d?.connected ? 'bg-success' : d?.configured ? 'bg-destructive' : 'bg-muted'"
        />
        <span v-if="d?.connected" class="text-sm">Connected to {{ d.product }} at {{ d.address }}</span>
        <span v-else-if="d?.configured" class="text-sm">
          Not connected to {{ d.address }}: retrying. Check the address and that the switcher is on the network.
        </span>
        <span v-else class="muted text-sm">No switcher set up.</span>
        <div class="ml-auto flex items-center gap-1">
          <RateSelect v-model="atemRate" label="Switcher auto-refresh rate" />
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Refresh switcher status"
            title="Refresh switcher status"
            :disabled="atem.isFetching.value"
            @click="atem.refetch()"
          >
            <RefreshCw :class="{ 'animate-spin': atem.isFetching.value }" />
          </Button>
        </div>
      </div>

      <table v-if="d?.connected" class="w-full text-sm">
        <thead>
          <tr class="muted text-left text-xs">
            <th class="py-1 pr-3 font-medium">Input</th>
            <th class="py-1 pr-3 font-medium">Switcher name</th>
            <th class="py-1 font-medium">Camera</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="i in d.inputs.filter((x) => x.number < 4000)" :key="i.number" class="border-t">
            <td class="num py-1 pr-3">{{ i.number }}</td>
            <td class="py-1 pr-3">
              {{ i.name }} <span class="muted text-xs">{{ i.short_name }}</span>
              <span v-if="i.number === d.program" class="ml-1 text-xs font-bold text-destructive">LIVE</span>
              <span v-else-if="i.number === d.preview" class="ml-1 text-xs font-bold text-success">PVW</span>
            </td>
            <td class="py-1">
              <RouterLink v-if="i.camera" :to="`/cameras/${i.camera}`" class="link">
                {{ cameraName(i.camera) ?? i.camera }}
              </RouterLink>
              <span v-else class="muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
      <p class="muted text-xs">
        Set which input each camera feeds with <strong>ATEM input</strong> on the camera's edit page.
      </p>
      <p v-for="c in unmatched" :key="c.slug" class="error text-xs">
        {{ c.name }} is set to input {{ c.atem_input }}, which the switcher doesn't have.
      </p>
    </Card>
  </div>
</template>
