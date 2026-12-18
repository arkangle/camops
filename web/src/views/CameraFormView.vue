<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import EntryForm from '@arkangle/govue-web/components/EntryForm.vue'
import FormField from '@arkangle/govue-web/components/FormField.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import { Input } from '@arkangle/govue-web/ui/input'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { Textarea } from '@arkangle/govue-web/ui/textarea'
import { createCamera, getCamera, updateCamera } from '@/lib/api'
import type { Camera, CameraCreate, Framing } from '@/types'

const props = defineProps<{ slug?: string }>()
const router = useRouter()
const route = useRoute()
const queryClient = useQueryClient()

const editing = computed(() => !!props.slug)
// An edit opened from the camera list returns there; otherwise to the camera's page.
const fromList = computed(() => route.query.from === 'list')

const camera = useQuery({
  queryKey: computed(() => ['camera', props.slug]),
  queryFn: () => getCamera(props.slug!),
  enabled: editing,
})

// Numbers are kept as strings so a blank field means "use the default".
interface Form {
  slug: string
  name: string
  host: string
  port: string
  framing: Framing
  address: string
  timeout_ms: string
  retries: string
  description: string
  atem_input: string
}

const form = reactive<Form>({
  slug: '',
  name: '',
  host: '',
  port: '',
  framing: 'ip',
  address: '1',
  timeout_ms: '2000',
  retries: '0',
  description: '',
  atem_input: '',
})

function fromCamera(c: Camera): Form {
  return {
    slug: c.slug,
    name: c.name,
    host: c.host,
    port: String(c.port),
    framing: c.framing,
    address: String(c.address),
    timeout_ms: String(c.timeout_ms),
    retries: String(c.retries),
    description: c.description,
    atem_input: c.atem_input ? String(c.atem_input) : '',
  }
}

watch(
  () => camera.data.value,
  (c) => c && Object.assign(form, fromCamera(c)),
  { immediate: true },
)

const defaultPort = computed(() => (form.framing === 'raw' ? 1259 : 52381))

// type=number inputs may hand back numbers, so normalise through String.
const num = (v: string | number) => (String(v).trim() === '' ? undefined : Number(v))

function body(): CameraCreate {
  return {
    slug: form.slug.trim(),
    name: form.name.trim(),
    host: form.host.trim(),
    port: num(form.port) ?? 0, // 0 = the framing default
    framing: form.framing,
    address: num(form.address),
    timeout_ms: num(form.timeout_ms),
    retries: num(form.retries),
    description: form.description,
    atem_input: num(form.atem_input) ?? 0, // 0 = not on the switcher
  }
}

const save = useMutation({
  mutationFn: async (): Promise<Camera> => {
    const next = body()
    if (!editing.value) return createCamera(next)
    // Send only what changed.
    const prev = camera.data.value!
    const patch: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(next)) {
      if (v !== undefined && v !== prev[k as keyof Camera]) patch[k] = v
    }
    return Object.keys(patch).length ? updateCamera(props.slug!, patch) : prev
  },
  onSuccess: (cam) => {
    queryClient.invalidateQueries({ queryKey: ['cameras'] })
    queryClient.invalidateQueries({ queryKey: ['camera'] })
    queryClient.invalidateQueries({ queryKey: ['atem'] }) // which camera is on which input
    router.push(editing.value && fromList.value ? '/cameras' : `/cameras/${cam.slug}`)
  },
})

function cancel() {
  router.push(editing.value && !fromList.value ? `/cameras/${props.slug}` : '/cameras')
}

</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader :title="editing ? `Edit ${camera.data.value?.name ?? slug}` : 'Add camera'" />

    <QueryState
      v-if="editing && !camera.data.value"
      :data="camera.data.value"
      :pending="camera.isPending.value"
      :error="camera.error.value"
      fallback="Could not load the camera."
    />

    <EntryForm
      v-else
      :submit-label="editing ? 'Save' : 'Add camera'"
      :pending="save.isPending.value"
      :error="save.error.value"
      error-fallback="Could not save the camera."
      @submit="save.mutate()"
      @cancel="cancel"
    >
      <FormField label="Name">
        <Input v-model="form.name" required maxlength="200" placeholder="Stage left" />
      </FormField>
      <FormField label="Slug">
        <Input
          v-model="form.slug"
          required
          pattern="[a-z0-9][a-z0-9\-]{0,62}"
          title="Lowercase letters, digits and dashes"
          placeholder="stage-left"
          class="font-mono"
        />
      </FormField>
      <FormField label="Host">
        <Input v-model="form.host" required maxlength="253" placeholder="192.168.1.50" class="font-mono" />
      </FormField>
      <div class="grid grid-cols-2 gap-4">
        <FormField label="Framing">
          <NativeSelect v-model="form.framing">
            <option value="ip">VISCA over IP</option>
            <option value="raw">Raw VISCA (UDP)</option>
          </NativeSelect>
        </FormField>
        <FormField label="Port">
          <Input v-model="form.port" type="number" min="1" max="65535" :placeholder="String(defaultPort)" />
        </FormField>
        <FormField label="VISCA address">
          <Input v-model="form.address" type="number" min="1" max="7" />
        </FormField>
        <FormField label="Timeout (ms)">
          <Input v-model="form.timeout_ms" type="number" min="50" max="60000" />
        </FormField>
        <FormField label="Retries">
          <Input v-model="form.retries" type="number" min="0" max="10" />
        </FormField>
        <FormField label="ATEM input">
          <Input v-model="form.atem_input" type="number" min="1" max="40" placeholder="None" />
        </FormField>
      </div>
      <FormField label="Description">
        <Textarea v-model="form.description" maxlength="2000" rows="3" />
      </FormField>
    </EntryForm>
  </div>
</template>
