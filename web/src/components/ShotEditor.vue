<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { ApiError } from '@arkangle/govue-web'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import { Dialog, DialogFooter, DialogHeader, DialogScrollContent, DialogTitle } from '@arkangle/govue-web/ui/dialog'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import { NativeSelect } from '@arkangle/govue-web/ui/native-select'
import { createButton, updateButton } from '@/lib/api'
import { presetsKey, ptzfKey } from '@/lib/useCommand'
import type { BroadcastButton, Camera, FocusMode, PresetRecord, Shot, ShotImage, Status } from '@/types'

const props = defineProps<{
  broadcastId: number
  cameras: Camera[]
  button: BroadcastButton | null
  /** For a new button: the camera to tick to start with (its column's Add). */
  initialCamera?: string
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [button: BroadcastButton] }>()
const queryClient = useQueryClient()

// One editable row per camera in the broadcast. Numbers stay strings while
// editing so blank means "not set".
interface Row {
  include: boolean
  mode: 'preset' | 'position'
  preset: string
  pan: string
  tilt: string
  zoom: string
  focusMode: '' | FocusMode
  focus: string
  // Saved exposure / white balance, kept as is (storing the button fills it in).
  image?: ShotImage
}

const name = ref('')
const rows = reactive<Record<string, Row>>({})
const error = ref<unknown>(null)
const saving = ref(false)

const str = (v: number | undefined | null) => (v == null ? '' : String(v))

function reset() {
  error.value = null
  name.value = props.button?.name ?? ''
  for (const key of Object.keys(rows)) delete rows[key]
  for (const c of props.cameras) {
    const sh = props.button?.shots.find((s) => s.camera === c.slug)
    rows[c.slug] = {
      include: props.button ? !!sh : c.slug === props.initialCamera,
      mode: sh?.preset != null ? 'preset' : 'position',
      preset: str(sh?.preset),
      pan: str(sh?.pan),
      tilt: str(sh?.tilt),
      zoom: str(sh?.zoom),
      focusMode: sh?.focus_mode ?? '',
      focus: str(sh?.focus),
      image: sh?.image,
    }
  }
}

watch(open, (o) => o && reset(), { immediate: true })

// Fill a row from the camera's live values (as its tile last read them).
function useCurrent(slug: string) {
  const s = queryClient.getQueryData<Status>(ptzfKey(slug))
  const r = rows[slug]
  if (!s || !r) return
  r.pan = str(s.pan)
  r.tilt = str(s.tilt)
  r.zoom = str(s.zoom)
  r.focusMode = s.focus_mode ?? ''
  r.focus = s.focus_mode === 'manual' ? str(s.focus) : ''
}
const hasLive = (slug: string) => queryClient.getQueryData<Status>(ptzfKey(slug))?.pan != null

const knownPresets = (slug: string) => queryClient.getQueryData<PresetRecord[]>(presetsKey(slug)) ?? []

const num = (v: string | number) => (String(v).trim() === '' ? undefined : Number(v))

/** Builds the shots, or returns an error message. */
function shots(): Shot[] | string {
  const out: Shot[] = []
  for (const c of props.cameras) {
    const r = rows[c.slug]
    if (!r?.include) continue
    if (r.mode === 'preset') {
      const p = num(r.preset)
      if (p === undefined) return `${c.name}: enter a preset number.`
      out.push({ camera: c.slug, preset: p, ...(r.image && { image: r.image }) })
    } else {
      const pan = num(r.pan)
      const tilt = num(r.tilt)
      const zoom = num(r.zoom)
      if (pan === undefined || tilt === undefined || zoom === undefined)
        return `${c.name}: enter pan, tilt and zoom (or use the current position).`
      const sh: Shot = { camera: c.slug, pan, tilt, zoom, ...(r.image && { image: r.image }) }
      if (r.focusMode) {
        sh.focus_mode = r.focusMode
        if (r.focusMode === 'manual' && num(r.focus) !== undefined) sh.focus = num(r.focus)
      }
      out.push(sh)
    }
  }
  if (!out.length) return 'Include at least one camera.'
  return out
}

// One line for a saved image, e.g. "Exposure Manual · iris 8 · shutter 12 · gain 2 · WB Indoor".
function imageLine(img: ShotImage) {
  const parts: string[] = []
  if (img.ae_mode) {
    const vals = (['iris', 'shutter', 'gain', 'bright', 'expcomp'] as const).filter((k) => img[k] != null)
    parts.push(`Exposure ${img.ae_mode}`, ...vals.map((k) => `${k} ${img[k]}`))
  }
  if (img.wb_mode) {
    parts.push(`WB ${img.wb_mode}`, ...(['rgain', 'bgain'] as const).filter((k) => img[k] != null).map((k) => `${k} ${img[k]}`))
  }
  return parts.join(' · ')
}

const included = computed(() => props.cameras.filter((c) => rows[c.slug]?.include).length)

async function save() {
  const list = shots()
  if (typeof list === 'string') {
    // MutationError shows ApiError messages; anything else gets the fallback.
    error.value = new ApiError(0, list)
    return
  }
  saving.value = true
  error.value = null
  try {
    const body = { name: name.value.trim(), shots: list }
    const saved = props.button
      ? await updateButton(props.broadcastId, props.button.id, body)
      : await createButton(props.broadcastId, body)
    emit('saved', saved)
    open.value = false
  } catch (err) {
    error.value = err
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogScrollContent class="sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ button ? `Edit ${button.name}` : initialCamera ? 'New Button' : 'New Scene' }}</DialogTitle>
      </DialogHeader>

      <form class="flex flex-col gap-4" @submit.prevent="save">
        <label class="flex flex-col gap-1.5 text-sm">
          <span class="font-medium">Name</span>
          <Input v-model="name" required maxlength="100" placeholder="Wide" />
          <span class="muted text-xs">One camera: goes in that camera's column. Several: a scene.</span>
        </label>

        <div class="flex flex-col gap-2">
          <span class="text-sm font-medium">
            Cameras <span class="muted font-normal">({{ included }} included)</span>
          </span>
          <div
            v-for="c in cameras"
            :key="c.slug"
            class="flex flex-col gap-2 rounded-md border p-3 text-sm"
            :class="rows[c.slug]?.include ? '' : 'opacity-70'"
          >
            <template v-if="rows[c.slug]">
              <div class="flex flex-wrap items-center gap-3">
                <label class="flex flex-1 items-center gap-2 font-medium">
                  <Checkbox v-model="rows[c.slug]!.include" />
                  {{ c.name }}
                </label>
                <NativeSelect v-if="rows[c.slug]!.include" v-model="rows[c.slug]!.mode" class="h-8 w-40 text-xs">
                  <option value="preset">Camera Preset</option>
                  <option value="position">Stored Position</option>
                </NativeSelect>
              </div>

              <template v-if="rows[c.slug]!.include">
                <div v-if="rows[c.slug]!.mode === 'preset'" class="flex flex-wrap items-center gap-2">
                  <Input
                    v-model="rows[c.slug]!.preset"
                    type="number"
                    min="0"
                    max="254"
                    class="w-24"
                    :list="`presets-${c.slug}`"
                    aria-label="Preset Number"
                  />
                  <datalist :id="`presets-${c.slug}`">
                    <option v-for="p in knownPresets(c.slug)" :key="p.number" :value="p.number" />
                  </datalist>
                  <span class="muted text-xs">
                    <template v-if="knownPresets(c.slug).length">
                      Set: {{ knownPresets(c.slug).map((p) => p.number).join(', ') }}
                    </template>
                    <template v-else>Holding the button stores this preset on the camera.</template>
                  </span>
                </div>
                <div v-else class="flex flex-wrap items-end gap-2">
                  <label class="flex flex-col gap-1 text-xs">
                    Pan <Input v-model="rows[c.slug]!.pan" type="number" min="-32768" max="32767" class="w-24" />
                  </label>
                  <label class="flex flex-col gap-1 text-xs">
                    Tilt <Input v-model="rows[c.slug]!.tilt" type="number" min="-32768" max="32767" class="w-24" />
                  </label>
                  <label class="flex flex-col gap-1 text-xs">
                    Zoom <Input v-model="rows[c.slug]!.zoom" type="number" min="0" max="65535" class="w-24" />
                  </label>
                  <label class="flex flex-col gap-1 text-xs">
                    Focus
                    <NativeSelect v-model="rows[c.slug]!.focusMode" class="w-28">
                      <option value="">Leave</option>
                      <option value="auto">Auto</option>
                      <option value="manual">Manual</option>
                    </NativeSelect>
                  </label>
                  <label v-if="rows[c.slug]!.focusMode === 'manual'" class="flex flex-col gap-1 text-xs">
                    Position <Input v-model="rows[c.slug]!.focus" type="number" min="0" max="65535" class="w-24" />
                  </label>
                  <Button type="button" variant="ghost" size="sm" :disabled="!hasLive(c.slug)" @click="useCurrent(c.slug)">
                    Use Current
                  </Button>
                </div>
                <div class="muted flex flex-wrap items-center gap-2 text-xs">
                  <template v-if="rows[c.slug]!.image">
                    <span>Image: {{ imageLine(rows[c.slug]!.image!) }}</span>
                    <button
                      type="button"
                      class="underline hover:text-foreground"
                      title="Recall leaves exposure and white balance alone, until the button is stored again"
                      @click="rows[c.slug]!.image = undefined"
                    >
                      Clear
                    </button>
                  </template>
                  <span v-else>Image: not saved; storing the button saves exposure and white balance.</span>
                </div>
              </template>
            </template>
          </div>
        </div>

        <MutationError :error="error" fallback="Could not save the button." />

        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ button ? 'Save' : 'Add Button' }}</Button>
        </DialogFooter>
      </form>
    </DialogScrollContent>
  </Dialog>
</template>
