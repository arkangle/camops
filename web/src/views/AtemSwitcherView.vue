<script setup lang="ts">
// One ATEM switcher: where it is, whether camops is connected, and which
// camera feeds each of its inputs. Without an id, adds a new switcher.
import { computed, reactive, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import EntryForm from '@arkangle/govue-web/components/EntryForm.vue'
import FormField from '@arkangle/govue-web/components/FormField.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Input } from '@arkangle/govue-web/ui/input'
import { Button } from '@arkangle/govue-web/ui/button'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { RefreshCw } from '@lucide/vue'
import RateSelect from '@/components/RateSelect.vue'
import { atemRate } from '@/lib/statusRate'
import { createSwitcher, deleteSwitcher, getSwitcher, listCameras, setAtemCamera, updateSwitcher } from '@/lib/api'
import { atemKey, useAtem, useAtemCommand } from '@/lib/useAtem'
import type { AtemSwitcher } from '@/types'

const props = defineProps<{ id?: number }>()
const router = useRouter()
const queryClient = useQueryClient()

const editing = computed(() => props.id !== undefined)
const sid = computed(() => props.id ?? 0)

const switcher = useQuery({
  queryKey: computed(() => ['switcher', sid.value]),
  queryFn: () => getSwitcher(sid.value),
  enabled: editing,
})
const cameras = useQuery({ queryKey: ['cameras'], queryFn: listCameras })
const atem = useAtem(sid)
const cmd = useAtemCommand(sid)
const d = computed(() => atem.data.value)

const form = reactive({ name: '', host: '', port: '' })
watch(
  () => switcher.data.value,
  (s) => s && Object.assign(form, { name: s.name, host: s.host, port: s.port === 9910 ? '' : String(s.port) }),
  { immediate: true },
)

const save = useMutation({
  mutationFn: (): Promise<AtemSwitcher> => {
    const body = {
      name: form.name.trim(),
      host: form.host.trim(),
      port: String(form.port).trim() ? Number(form.port) : 0,
    }
    return editing.value ? updateSwitcher(sid.value, body) : createSwitcher(body)
  },
  onSuccess: (s) => {
    queryClient.setQueryData(['switcher', s.id], s)
    queryClient.invalidateQueries({ queryKey: ['switchers'] })
    queryClient.invalidateQueries({ queryKey: atemKey(s.id) })
    queryClient.invalidateQueries({ queryKey: ['broadcast'] }) // a broadcast shows its switcher's name
    if (!editing.value) router.replace(`/atem/${s.id}`)
  },
})

const remove = useMutation({
  mutationFn: () => deleteSwitcher(sid.value),
  onSuccess: () => {
    queryClient.invalidateQueries({ queryKey: ['switchers'] })
    queryClient.invalidateQueries({ queryKey: ['broadcast'] })
    router.push('/atem')
  },
})

async function onDelete() {
  const ok = await confirm({
    title: `Delete ${switcher.data.value?.name ?? 'this switcher'}?`,
    description: 'camops disconnects from it. Broadcasts that use it are left without a switcher.',
    confirmLabel: 'Delete',
    destructive: true,
  })
  if (ok) remove.mutate()
}

// Auto transition length in seconds, when the video mode's frame rate is known.
const fps = computed(() => d.value?.frame_rate ?? 0)
const seconds = (frames: number) => (fps.value ? `${+(frames / fps.value).toFixed(2)}s` : '')
const cameraName = (slug: string) => cameras.data.value?.find((c) => c.slug === slug)?.name ?? slug

// Cameras can be put on inputs 1-40 (not Black, bars, colours and the like).
const assignable = (n: number) => n >= 1 && n <= 40
const setCamera = (input: number, slug: string) => cmd.run((id) => setAtemCamera(id, input, slug))
// Cameras on an input the connected switcher doesn't have.
const unmatched = computed(() =>
  d.value?.connected ? d.value.cameras.filter((c) => !d.value!.inputs.some((i) => i.number === c.input)) : [],
)
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader :title="editing ? (switcher.data.value?.name ?? 'Switcher') : 'New Switcher'">
      <template #subtitle>An ATEM switcher that decides which camera is live.</template>
      <template #actions>
        <IconButton
          v-if="editing"
          label="Delete Switcher"
          icon="delete"
          variant="danger"
          :disabled="remove.isPending.value"
          @click="onDelete"
        />
        <IconButton label="Back to Switchers" icon="back" to="/atem" />
      </template>
    </PageHeader>

    <MutationError :error="remove.error.value" fallback="Could not delete the switcher." />

    <QueryState
      v-if="editing && !switcher.data.value"
      :data="switcher.data.value"
      :pending="switcher.isPending.value"
      :error="switcher.error.value"
      fallback="Could not load the switcher."
    />

    <template v-else>
      <Card>
        <EntryForm
          variant="nested"
          :submit-label="editing ? 'Save and Connect' : 'Add and Connect'"
          :pending="save.isPending.value"
          :error="save.error.value"
          error-fallback="Could not save the switcher."
          @submit="save.mutate()"
          @cancel="router.push('/atem')"
        >
          <FormField label="Name">
            <Input v-model="form.name" required maxlength="100" placeholder="Main" />
          </FormField>
          <div class="grid grid-cols-[1fr_8rem] gap-4">
            <FormField label="Host">
              <Input v-model="form.host" required maxlength="253" placeholder="192.168.1.240" class="font-mono" />
              <span class="muted text-xs">Hostname or IP address.</span>
            </FormField>
            <FormField label="Port">
              <Input v-model="form.port" type="number" min="1" max="65535" placeholder="9910" />
            </FormField>
          </div>
        </EntryForm>
      </Card>

      <Card v-if="editing">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-sm font-semibold">Connection</h3>
          <span class="size-2 rounded-full" :class="d?.connected ? 'bg-success' : d ? 'bg-destructive' : 'bg-muted'" />
          <span v-if="d?.connected" class="text-sm">
            Connected to {{ d.product }} at {{ d.address }}
            <span class="muted">· Auto: {{ d.mix_rate }} frames<template v-if="fps"> ({{ seconds(d.mix_rate) }})</template></span>
          </span>
          <span v-else-if="d" class="text-sm">
            Not connected to {{ d.address }}: retrying. Check the address and that the switcher is on the network.
          </span>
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
                <NativeSelect
                  v-if="assignable(i.number)"
                  :model-value="i.camera ?? ''"
                  :disabled="cmd.busy.value"
                  :aria-label="`Camera on input ${i.number}`"
                  class="h-8 w-56"
                  @update:model-value="(v) => setCamera(i.number, String(v ?? ''))"
                >
                  <option value="">—</option>
                  <option v-for="c in cameras.data.value" :key="c.slug" :value="c.slug">{{ c.name }}</option>
                </NativeSelect>
                <span v-else class="muted">—</span>
              </td>
            </tr>
          </tbody>
        </table>
        <template v-else-if="d">
          <p v-if="d.cameras.length" class="text-sm">
            Cameras on inputs:
            <template v-for="(c, n) in d.cameras" :key="c.input">
              {{ n ? ', ' : '' }}{{ c.input }} {{ cameraName(c.camera) }}
            </template>
          </p>
          <p class="muted text-xs">Connect to the switcher to choose which camera is on each input.</p>
        </template>
        <p v-if="d?.connected" class="muted text-xs">
          A camera is on at most one input of a switcher; picking it for another input moves it there.
        </p>
        <p v-for="c in unmatched" :key="c.input" class="error text-xs">
          {{ cameraName(c.camera) }} is on input {{ c.input }}, which the switcher doesn't have.
          <button type="button" class="link" @click="setCamera(c.input, '')">Remove</button>
        </p>
        <MutationError v-if="cmd.error.value" :error="cmd.error.value" fallback="Could not set the camera." />
      </Card>
    </template>
  </div>
</template>
