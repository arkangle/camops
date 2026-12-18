<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { Plus } from '@lucide/vue'
import { confirm, errorMessage } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import ShotButtonItem from './ShotButtonItem.vue'
import ShotEditor from './ShotEditor.vue'
import { cameraApi, deleteButton, orderButtons, recallButton, storeButton } from '@/lib/api'
import { presetsKey, useLiveRefresh } from '@/lib/useCommand'
import { ptzfParts } from '@/lib/statusParts'
import { useLongPress } from '@/lib/useLongPress'
import { confirmChanges } from '@/lib/confirmSetting'
import type { LastAction } from '@/lib/buttonStyles'
import type { Broadcast, BroadcastButton, ButtonRun } from '@/types'

const props = defineProps<{ broadcast: Broadcast }>()
const queryClient = useQueryClient()
const live = useLiveRefresh()

const broadcastKey = computed(() => ['broadcast', props.broadcast.id])
const camName = (slug: string) => props.broadcast.cameras.find((c) => c.slug === slug)?.name ?? slug

// A button that moves one camera lives in that camera's column; one that
// moves several is a scene. Both keep the broadcast's button order.
const columns = computed(() =>
  props.broadcast.cameras.map((c) => ({
    camera: c,
    buttons: props.broadcast.buttons.filter((b) => b.shots.length === 1 && b.shots[0]!.camera === c.slug),
  })),
)
const scenes = computed(() => props.broadcast.buttons.filter((b) => b.shots.length > 1))

const SCENE = '\u0000scene' // group key for scenes; can't clash with a camera slug
const groupOf = (bt: BroadcastButton) => (bt.shots.length > 1 ? SCENE : bt.shots[0]!.camera)

const editing = ref(false)
const editorOpen = ref(false)
const editingButton = ref<BroadcastButton | null>(null)
const editorCamera = ref<string | undefined>()

// The current shot of each group (camera column, or scenes), and how it got there.
const selected = reactive<Record<string, { id: number; action: LastAction }>>({})
const selectionOf = (bt: BroadcastButton) => {
  const s = selected[groupOf(bt)]
  return s?.id === bt.id ? s.action : null
}
function select(bt: BroadcastButton, action: LastAction) {
  const cams = new Set(bt.shots.map((s) => s.camera))
  if (groupOf(bt) === SCENE) {
    // A scene moves its cameras: their columns' shots are no longer current.
    for (const c of cams) delete selected[c]
  } else {
    // Moving one camera breaks the current scene if it uses that camera.
    const sc = selected[SCENE]
    const scene = sc && props.broadcast.buttons.find((b) => b.id === sc.id)
    if (scene?.shots.some((s) => cams.has(s.camera))) delete selected[SCENE]
  }
  selected[groupOf(bt)] = { id: bt.id, action }
}

const busy = ref<number | null>(null)
// Per-camera failures of the last recall/store, or a request error.
const failures = ref<{ camera: string; error?: string }[]>([])
const error = ref<unknown>(null)

function afterRun(bt: BroadcastButton, run: ButtonRun | undefined) {
  failures.value = run?.results.filter((r) => r.error) ?? []
  // Re-read what the shots could have moved, and the preset records they touched.
  for (const sh of bt.shots) {
    live.request(sh.camera, cameraApi(sh.camera), ptzfParts)
    if (sh.preset != null) queryClient.invalidateQueries({ queryKey: presetsKey(sh.camera) })
  }
}

async function recall(bt: BroadcastButton) {
  select(bt, 'recall')
  busy.value = bt.id
  error.value = null
  try {
    afterRun(bt, await recallButton(props.broadcast.id, bt.id))
  } catch (err) {
    error.value = err
  } finally {
    busy.value = null
  }
}

async function store(bt: BroadcastButton) {
  const ok =
    !confirmChanges.value ||
    (await confirm({
      title: `Store ${bt.name}?`,
      description:
        'Saves where each of its cameras is now: preset shots store the camera preset, position shots save ' +
        'pan/tilt/zoom/focus into the button.',
      confirmLabel: 'Store',
    }))
  if (!ok) return
  select(bt, 'store')
  busy.value = bt.id
  error.value = null
  try {
    const run = await storeButton(props.broadcast.id, bt.id)
    queryClient.setQueryData<Broadcast>(broadcastKey.value, (b) =>
      b ? { ...b, buttons: b.buttons.map((x) => (x.id === bt.id ? run.button : x)) } : b,
    )
    afterRun(bt, run)
  } catch (err) {
    error.value = err
  } finally {
    busy.value = null
  }
}

const press = useLongPress<number>()
const handlers = (bt: BroadcastButton) => press.bind(bt.id, { short: () => recall(bt), long: () => store(bt) })

function openEditor(bt: BroadcastButton | null, camera?: string) {
  editingButton.value = bt
  editorCamera.value = camera
  editorOpen.value = true
}

function onSaved() {
  queryClient.invalidateQueries({ queryKey: broadcastKey.value })
}

async function remove(bt: BroadcastButton) {
  const ok =
    !confirmChanges.value ||
    (await confirm({ title: `Delete ${bt.name}?`, confirmLabel: 'Delete', destructive: true }))
  if (!ok) return
  try {
    await deleteButton(props.broadcast.id, bt.id)
    for (const [k, v] of Object.entries(selected)) if (v.id === bt.id) delete selected[k]
    queryClient.invalidateQueries({ queryKey: broadcastKey.value })
  } catch (err) {
    error.value = err
  }
}

// Moves a button past its neighbour in the same group (column or scenes),
// by swapping the two in the broadcast's overall order.
async function move(group: BroadcastButton[], i: number, by: number) {
  const a = group[i]
  const b = group[i + by]
  if (!a || !b) return
  const ids = props.broadcast.buttons.map((x) => x.id)
  const ia = ids.indexOf(a.id)
  const ib = ids.indexOf(b.id)
  ;[ids[ia], ids[ib]] = [b.id, a.id]
  try {
    queryClient.setQueryData(broadcastKey.value, await orderButtons(props.broadcast.id, ids))
  } catch (err) {
    error.value = err
  }
}
</script>

<template>
  <Card>
    <div class="flex flex-wrap items-center gap-3">
      <h3 class="text-sm font-semibold">Buttons</h3>
      <label class="ml-auto flex items-center gap-1.5 text-sm">
        <Checkbox v-model="confirmChanges" />
        Confirm?
      </label>
      <Button size="sm" :variant="editing ? 'default' : 'outline'" @click="editing = !editing">
        {{ editing ? 'Done' : 'Edit buttons' }}
      </Button>
    </div>

    <p v-if="!broadcast.buttons.length && !editing" class="muted text-sm">
      No buttons yet. Choose <strong>Edit buttons</strong> to add shots for one camera, or scenes that move several.
    </p>

    <!-- Single-camera buttons: a column per camera, in tile order. -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]">
      <div v-for="col in columns" :key="col.camera.slug" class="flex flex-col gap-2">
        <h4 class="truncate text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          {{ col.camera.name }}
        </h4>
        <ShotButtonItem
          v-for="(bt, i) in col.buttons"
          :key="bt.id"
          :button="bt"
          :editing="editing"
          :selected="selectionOf(bt)"
          :busy="busy === bt.id"
          :holding="press.holding.value === bt.id"
          :handlers="handlers(bt)"
          :chips="false"
          :cam-name="camName"
          vertical
          :can-prev="i > 0"
          :can-next="i < col.buttons.length - 1"
          @edit="openEditor(bt)"
          @remove="remove(bt)"
          @move="(by) => move(col.buttons, i, by)"
        />
        <p v-if="!col.buttons.length && !editing" class="muted text-xs">No buttons</p>
        <Button v-if="editing" variant="outline" size="sm" class="border-dashed" @click="openEditor(null, col.camera.slug)">
          <Plus /> Add
        </Button>
      </div>
    </div>

    <!-- Buttons that move several cameras at once. -->
    <div v-if="scenes.length || editing" class="flex flex-col gap-2">
      <h4 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Scenes</h4>
      <div class="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-4">
        <ShotButtonItem
          v-for="(bt, i) in scenes"
          :key="bt.id"
          :button="bt"
          :editing="editing"
          :selected="selectionOf(bt)"
          :busy="busy === bt.id"
          :holding="press.holding.value === bt.id"
          :handlers="handlers(bt)"
          chips
          :cam-name="camName"
          :vertical="false"
          :can-prev="i > 0"
          :can-next="i < scenes.length - 1"
          @edit="openEditor(bt)"
          @remove="remove(bt)"
          @move="(by) => move(scenes, i, by)"
        />
        <Button v-if="editing" variant="outline" class="h-auto min-h-12 border-dashed" @click="openEditor(null)">
          <Plus /> Add scene
        </Button>
      </div>
    </div>

    <p v-if="!editing && broadcast.buttons.length" class="muted text-xs">
      Click to recall; hold 2s to store where the cameras are now.
    </p>
    <p v-if="error" class="error text-sm">{{ errorMessage(error, 'Request failed.') }}</p>
    <ul v-if="failures.length" class="error text-sm">
      <li v-for="f in failures" :key="f.camera">{{ camName(f.camera) }}: {{ f.error }}</li>
    </ul>

    <ShotEditor
      v-model:open="editorOpen"
      :broadcast-id="broadcast.id"
      :cameras="broadcast.cameras"
      :button="editingButton"
      :initial-camera="editorCamera"
      @saved="onSaved"
    />
  </Card>
</template>
