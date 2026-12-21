<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { ArrowDown, ArrowUp } from '@lucide/vue'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import EntryForm from '@arkangle/govue-web/components/EntryForm.vue'
import FormField from '@arkangle/govue-web/components/FormField.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import { Input } from '@arkangle/govue-web/ui/input'
import { Textarea } from '@arkangle/govue-web/ui/textarea'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { Button } from '@arkangle/govue-web/ui/button'
import { createBroadcast, getBroadcast, listCameras, listSwitchers, updateBroadcast } from '@/lib/api'
import { keyLabel, keyProblem, normalizeKey } from '@/lib/cameraKeys'
import type { Broadcast } from '@/types'

const props = defineProps<{ id?: number }>()
const router = useRouter()
const route = useRoute()
const queryClient = useQueryClient()

const editing = computed(() => props.id !== undefined)
// Opened from the list: return there; otherwise to the broadcast.
const fromList = computed(() => route.query.from === 'list')

const cameras = useQuery({ queryKey: ['cameras'], queryFn: listCameras })
const switchers = useQuery({ queryKey: ['switchers'], queryFn: listSwitchers })
const broadcast = useQuery({
  queryKey: computed(() => ['broadcast', props.id]),
  queryFn: () => getBroadcast(props.id!),
  enabled: editing,
})

// switcher: the switcher's id as a string; '0' for none. keys: each camera's
// select key by slug (absent for none).
const form = reactive({
  name: '',
  description: '',
  cameras: [] as string[],
  keys: {} as Record<string, string>,
  switcher: '0',
})

watch(
  () => broadcast.data.value,
  (b) => {
    if (!b) return
    form.name = b.name
    form.description = b.description
    form.cameras = b.cameras.map((c) => c.slug)
    form.keys = Object.fromEntries(b.cameras.filter((c) => c.key).map((c) => [c.slug, c.key!]))
    form.switcher = String(b.atem_switcher?.id ?? 0)
  },
  { immediate: true },
)

const nameOf = (slug: string) => cameras.data.value?.find((c) => c.slug === slug)?.name ?? slug

function toggle(slug: string, on: boolean | 'indeterminate') {
  form.cameras = on === true ? [...form.cameras, slug] : form.cameras.filter((s) => s !== slug)
}

// The Key field records the key pressed (F1–F12 too, which can't be typed
// into a text box). Backspace or Delete clears it; Tab moves on as usual.
function captureKey(slug: string, e: KeyboardEvent) {
  if (e.key === 'Tab' || e.ctrlKey || e.metaKey || e.altKey) return
  e.preventDefault()
  if (e.key === 'Backspace' || e.key === 'Delete') {
    delete form.keys[slug]
    return
  }
  const k = normalizeKey(e.key)
  if (k) form.keys[slug] = k
}

// What's wrong with each camera's key, by slug; checked again by the server.
const keyProblems = computed(() => {
  const out: Record<string, string> = {}
  const seen = new Map<string, string>()
  for (const slug of form.cameras) {
    const k = form.keys[slug]
    if (!k) continue
    const problem = keyProblem(k, seen)
    if (problem) out[slug] = problem
    else seen.set(k, nameOf(slug))
  }
  return out
})
const hasKeyProblems = computed(() => Object.keys(keyProblems.value).length > 0)

function submit() {
  if (!hasKeyProblems.value) save.mutate()
}

function move(i: number, by: number) {
  const list = [...form.cameras]
  const j = i + by
  if (j < 0 || j >= list.length) return
  ;[list[i], list[j]] = [list[j]!, list[i]!]
  form.cameras = list
}

const save = useMutation({
  mutationFn: (): Promise<Broadcast> => {
    const body = {
      name: form.name.trim(),
      description: form.description,
      cameras: form.cameras,
      // Only cameras still in the broadcast; the others have no key.
      camera_keys: Object.fromEntries(form.cameras.filter((s) => form.keys[s]).map((s) => [s, form.keys[s]!])),
      atem_switcher_id: Number(form.switcher),
    }
    return editing.value ? updateBroadcast(props.id!, body) : createBroadcast(body)
  },
  onSuccess: (b) => {
    queryClient.invalidateQueries({ queryKey: ['broadcasts'] })
    queryClient.setQueryData(['broadcast', b.id], b)
    router.push(editing.value && fromList.value ? '/broadcasts' : `/broadcasts/${b.id}`)
  },
})

const removedWithShots = computed(() => {
  const b = broadcast.data.value
  if (!b) return []
  return b.cameras
    .filter((c) => !form.cameras.includes(c.slug) && b.buttons.some((bt) => bt.shots.some((s) => s.camera === c.slug)))
    .map((c) => c.name)
})

function cancel() {
  router.push(editing.value && !fromList.value ? `/broadcasts/${props.id}` : '/broadcasts')
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader :title="editing ? `Edit ${broadcast.data.value?.name ?? 'Broadcast'}` : 'New Broadcast'" />

    <QueryState
      v-if="editing && !broadcast.data.value"
      :data="broadcast.data.value"
      :pending="broadcast.isPending.value"
      :error="broadcast.error.value"
      fallback="Could not load the broadcast."
    />

    <EntryForm
      v-else
      :submit-label="editing ? 'Save' : 'Create Broadcast'"
      :pending="save.isPending.value"
      :error="save.error.value"
      error-fallback="Could not save the broadcast."
      @submit="submit"
      @cancel="cancel"
    >
      <FormField label="Name">
        <Input v-model="form.name" required maxlength="200" placeholder="Sunday service" />
      </FormField>
      <FormField label="Description">
        <Textarea v-model="form.description" maxlength="2000" rows="2" />
      </FormField>

      <FormField label="Switcher">
        <NativeSelect v-model="form.switcher">
          <option value="0">None</option>
          <option v-for="s in switchers.data.value" :key="s.id" :value="String(s.id)">{{ s.name }}</option>
        </NativeSelect>
        <span class="muted text-xs">
          The ATEM switcher this broadcast controls. With none, the broadcast has no switcher panel.
          <RouterLink to="/atem" class="link">Manage switchers</RouterLink>
        </span>
      </FormField>

      <div class="flex flex-col gap-2 text-sm">
        <span class="font-medium">Cameras</span>
        <p v-if="cameras.isPending.value" class="muted">Loading cameras…</p>
        <p v-else-if="!cameras.data.value?.length" class="muted">
          No cameras registered. <RouterLink to="/cameras/new" class="link">Add one</RouterLink>.
        </p>
        <label v-for="c in cameras.data.value" :key="c.slug" class="flex items-center gap-2">
          <Checkbox
            :model-value="form.cameras.includes(c.slug)"
            @update:model-value="(v) => toggle(c.slug, v)"
          />
          {{ c.name }} <span class="muted font-mono text-xs">{{ c.slug }}</span>
        </label>
      </div>

      <div v-if="form.cameras.length" class="flex flex-col gap-1 text-sm">
        <span class="font-medium">Order on Screen and Keys</span>
        <ol class="flex flex-col gap-1">
          <li v-for="(slug, i) in form.cameras" :key="slug" class="flex flex-col gap-1 rounded-md border px-2 py-1">
            <div class="flex items-center gap-2">
              <span class="num muted w-5">{{ i + 1 }}</span>
              <span class="flex-1">{{ nameOf(slug) }}</span>
              <button
                type="button"
                class="num h-7 w-14 rounded-md border bg-background px-1 text-center text-xs outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
                :class="keyProblems[slug] ? 'border-destructive' : form.keys[slug] ? '' : 'muted'"
                :aria-label="`Key for ${nameOf(slug)}`"
                title="Click, then press a key (F1–F12 too). Backspace clears."
                @keydown="(e) => captureKey(slug, e)"
              >
                {{ form.keys[slug] ? keyLabel(form.keys[slug]!) : 'No key' }}
              </button>
              <Button type="button" variant="ghost" size="icon-xs" :disabled="i === 0" aria-label="Move Up" @click="move(i, -1)">
                <ArrowUp />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                :disabled="i === form.cameras.length - 1"
                aria-label="Move Down"
                @click="move(i, 1)"
              >
                <ArrowDown />
              </Button>
            </div>
            <p v-if="keyProblems[slug]" class="error pl-7 text-xs">{{ keyProblems[slug] }}</p>
          </li>
        </ol>
        <p class="muted text-xs">
          Press a camera's key on the broadcast page to select it. Click a Key box, then press the key: one character or
          F1–F12. Backspace clears it.
        </p>
        <p v-if="hasKeyProblems" class="error text-xs">Fix the keys above to save.</p>
      </div>

      <p v-if="removedWithShots.length" class="error text-sm">
        Removing {{ removedWithShots.join(', ') }} deletes their shots from this broadcast's buttons.
      </p>
    </EntryForm>
  </div>
</template>
