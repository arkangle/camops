<script setup lang="ts">
// Where the ATEM switcher is, whether camops is connected, and which camera
// feeds each of its inputs (set on each camera's edit page).
import { computed, reactive, ref, watch } from 'vue'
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
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import { atemMixRate, getAtemSettings, listCameras, setAtemSettings } from '@/lib/api'
import { atemKey, useAtem, useAtemCommand } from '@/lib/useAtem'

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

// Auto transition length, entered in frames (what the switcher counts in),
// with the approximate seconds shown when the video mode's frame rate is known.
const fps = computed(() => d.value?.frame_rate ?? 0)
const seconds = (frames: number) => (fps.value ? `${+(frames / fps.value).toFixed(2)}s` : '')
const rateInput = ref('')
watch(
  () => d.value?.mix_rate,
  (rate) => {
    if (rate) rateInput.value = String(rate)
  },
  { immediate: true },
)
const rateFrames = computed(() => {
  const v = Number(rateInput.value)
  return String(rateInput.value).trim() && Number.isInteger(v) ? v : 0
})
const rateValid = computed(() => rateFrames.value >= 1 && rateFrames.value <= 250)
const rateCmd = useAtemCommand()
const saveRate = () => rateValid.value && rateCmd.run(() => atemMixRate(rateFrames.value))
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
    <PageHeader title="ATEM Switcher">
      <template #subtitle>The switcher that decides which camera is live.</template>
    </PageHeader>

    <EntryForm
      submit-label="Save and Connect"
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

    <Card v-if="d?.connected">
      <h3 class="text-sm font-semibold">Auto Transition</h3>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="saveRate">
        <FormField label="Length (frames)">
          <Input v-model="rateInput" type="number" min="1" max="250" step="1" class="w-32" />
        </FormField>
        <span class="muted pb-2 text-sm">
          <template v-if="rateValid"><template v-if="fps">≈ {{ seconds(rateFrames) }} at {{ +fps.toFixed(2) }} fps</template></template>
          <span v-else class="error">1–250 frames</span>
        </span>
        <Button type="submit" :disabled="!rateValid || rateCmd.busy.value || rateFrames === d.mix_rate">Save</Button>
      </form>
      <p class="muted text-xs">How long Auto's mix takes, the same as Rate on the switcher.</p>
      <MutationError v-if="rateCmd.error.value" :error="rateCmd.error.value" fallback="Could not set the transition length." />
    </Card>

    <Card>
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-sm font-semibold">Connection</h3>
        <span
          class="size-2 rounded-full"
          :class="d?.connected ? 'bg-success' : d?.configured ? 'bg-destructive' : 'bg-muted'"
        />
        <span v-if="d?.connected" class="text-sm">
          Connected to {{ d.product }} at {{ d.address }}
          <span class="muted">· Auto: {{ d.mix_rate }} frames<template v-if="fps"> ({{ seconds(d.mix_rate) }})</template></span>
        </span>
        <span v-else-if="d?.configured" class="text-sm">
          Not connected to {{ d.address }}: retrying. Check the address and that the switcher is on the network.
        </span>
        <span v-else class="muted text-sm">No switcher set up.</span>
        <div class="ml-auto flex items-center gap-1">
          <RateSelect v-model="atemRate" label="Switcher Auto-Refresh Rate" />
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Refresh Switcher Status"
            title="Refresh Switcher Status"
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
            <th class="py-1 pr-3 font-medium">Switcher Name</th>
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
