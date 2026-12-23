<script setup lang="ts">
import { computed, reactive, ref, toRef, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { Plus } from '@lucide/vue'
import { confirm, errorMessage } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Checkbox } from '@arkangle/govue-web/ui/checkbox'
import ShotButtonItem from './ShotButtonItem.vue'
import PresetColumnButtons from './PresetColumnButtons.vue'
import ShotEditor from './ShotEditor.vue'
import TallyBadge from './TallyBadge.vue'
import { cameraApi, deleteButton, orderButtons, recallButton, storeButton } from '@/lib/api'
import { presetsKey, useLiveRefresh } from '@/lib/useCommand'
import { ptzfParts } from '@/lib/statusParts'
import { useLongPress } from '@/lib/useLongPress'
import { presetKeyHeld, usePresetKeys } from '@/lib/usePresetKeys'
import { useLiveGuard } from '@/lib/useLiveGuard'
import { confirmChanges, fullPresets, includePresets, protectLive } from '@/lib/confirmSetting'
import type { LastAction } from '@/lib/buttonStyles'
import type { Broadcast, BroadcastButton, ButtonRun } from '@/types'

const props = defineProps<{
  broadcast: Broadcast
  /** The page's active camera: keypad 1–9 work its preset buttons. */
  active: string
}>()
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
// Keys shared by selection, long-press and busy state: named buttons and a
// column's preset buttons.
const keyOf = (bt: BroadcastButton) => `b${bt.id}`
const presetKey = (slug: string, n: number) => `p${slug}:${n}`

const editing = ref(false)
const editorOpen = ref(false)
const editingButton = ref<BroadcastButton | null>(null)
const editorCamera = ref<string | undefined>()

// The current shot of each group (camera column, or scenes), and how it got there.
const selected = reactive<Record<string, { key: string; action: LastAction }>>({})
const selectionOf = (bt: BroadcastButton) => {
  const s = selected[groupOf(bt)]
  return s?.key === keyOf(bt) ? s.action : null
}
const presetSelection = (slug: string, n: number) => {
  const s = selected[slug]
  return s?.key === presetKey(slug, n) ? s.action : null
}
function selectKey(group: string, key: string, cams: Set<string>, action: LastAction) {
  if (group === SCENE) {
    // A scene moves its cameras: their columns' shots are no longer current.
    for (const c of cams) delete selected[c]
  } else {
    // Moving one camera breaks the current scene if it uses that camera.
    const sc = selected[SCENE]
    const scene = sc && props.broadcast.buttons.find((b) => keyOf(b) === sc.key)
    if (scene?.shots.some((s) => cams.has(s.camera))) {
      dropKey(sc.key) // a broken scene's live camera no longer waits for it
      delete selected[SCENE]
    }
  }
  selected[group] = { key, action }
}
const select = (bt: BroadcastButton, action: LastAction) =>
  selectKey(groupOf(bt), keyOf(bt), new Set(bt.shots.map((s) => s.camera)), action)

const busy = ref<string | null>(null)
// Per-camera failures of the last recall/store, or a request error.
const failures = ref<{ camera: string; error?: string }[]>([])
const error = ref<unknown>(null)

function afterRun(bt: BroadcastButton, run: ButtonRun | undefined, action: 'recall' | 'store') {
  failures.value = run?.results.filter((r) => r.error) ?? []
  // A store only reads the cameras (or saves their presets): nothing moved,
  // so nothing to re-read. A recalled position shot comes back with the
  // camera's tile state: use it. Anything else (preset shots, still moving;
  // failures) is re-read. Either way the preset records the shots touched are.
  const states = new Map(run?.results.flatMap((r) => (r.status ? [[r.camera, r.status] as const] : [])))
  for (const sh of bt.shots) {
    if (sh.preset != null) queryClient.invalidateQueries({ queryKey: presetsKey(sh.camera) })
    if (action === 'store') continue
    const st = states.get(sh.camera)
    if (st) void live.apply(sh.camera, st)
    else if (!run || run.results.some((r) => r.camera === sh.camera)) live.request(sh.camera, cameraApi(sh.camera), ptzfParts)
  }
}

// ---- Protect?: presses on the live camera wait until it's off program ----

// The broadcast's switcher, for which camera is live.
const { atem, guarding, isLive } = useLiveGuard(() => props.broadcast.atem_switcher?.id ?? 0)

// At most one waiting press per camera, by camera slug: the button's key and
// group, and what to run once the camera is off program.
type Waiting = { key: string; group: string; run: () => Promise<void> }
const pending = reactive<Record<string, Waiting>>({})

// Drops every waiting press of button key, and its yellow/orange selection.
function dropKey(key: string) {
  for (const [cam, w] of Object.entries(pending)) {
    if (w.key !== key) continue
    delete pending[cam]
    const s = selected[w.group]
    if (s?.key === key && (s.action === 'pending' || s.action === 'partial')) delete selected[w.group]
  }
}
// Drops the waiting press on a camera (and the rest of its button's).
function dropCamera(cam: string) {
  const w = pending[cam]
  if (w) dropKey(w.key)
}

// Runs presses whose camera has come off program. Waits out transitions, and
// keeps them while the switcher is offline rather than guessing.
watch(
  () => atem.data.value,
  (d) => {
    if (!d?.connected || d.in_transition) return
    for (const [cam, w] of Object.entries(pending)) {
      if (isLive(cam)) continue
      delete pending[cam]
      void w.run().then(() => {
        // Green once nothing of the button still waits.
        const s = selected[w.group]
        if (s?.key === w.key && !Object.values(pending).some((x) => x.key === w.key)) s.action = 'recall'
      })
    }
  },
)
// Unticking Protect? drops waiting presses without running them.
watch(protectLive, (on) => {
  if (!on) for (const cam of Object.keys(pending)) dropCamera(cam)
})
// Waiting presses run when the switcher state shows the camera off program:
// at the switcher's refresh rate, or at once for a cut made in camops.

async function runRecall(bt: BroadcastButton, cameras?: string[]) {
  busy.value = keyOf(bt)
  error.value = null
  try {
    afterRun(bt, await recallButton(props.broadcast.id, bt.id, cameras), 'recall')
  } catch (err) {
    error.value = err
  } finally {
    busy.value = null
  }
}

async function recall(bt: BroadcastButton) {
  const key = keyOf(bt)
  const cams = bt.shots.map((s) => s.camera)
  const live = guarding.value ? cams.filter(isLive) : []
  // Clicking a waiting button again cancels it.
  if (live.length && live.every((c) => pending[c]?.key === key)) {
    dropKey(key)
    return
  }
  for (const c of cams) dropCamera(c)
  if (!live.length) {
    select(bt, 'recall')
    return runRecall(bt)
  }
  for (const c of live) pending[c] = { key, group: groupOf(bt), run: () => runRecall(bt, [c]) }
  const now = cams.filter((c) => !live.includes(c))
  // A scene moves its other cameras now and waits (orange) on the live one;
  // a column button just waits (yellow).
  select(bt, now.length ? 'partial' : 'pending')
  if (now.length) await runRecall(bt, now)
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
  busy.value = keyOf(bt)
  error.value = null
  try {
    const run = await storeButton(props.broadcast.id, bt.id)
    queryClient.setQueryData<Broadcast>(broadcastKey.value, (b) =>
      b ? { ...b, buttons: b.buttons.map((x) => (x.id === bt.id ? run.button : x)) } : b,
    )
    afterRun(bt, run, 'store')
  } catch (err) {
    error.value = err
  } finally {
    busy.value = null
  }
}

const press = useLongPress<string>()
const handlers = (bt: BroadcastButton) => press.bind(keyOf(bt), { short: () => recall(bt), long: () => store(bt) })

// ---- a column's "Preset #N" buttons (the Presets? checkbox) ----

async function presetOp(slug: string, n: number, action: 'recall' | 'store') {
  if (action === 'recall') {
    const key = presetKey(slug, n)
    if (pending[slug]?.key === key) return dropKey(key) // clicked again: cancel
    dropCamera(slug)
    if (guarding.value && isLive(slug)) {
      pending[slug] = { key, group: slug, run: () => runPreset(slug, n, 'recall') }
      selectKey(slug, key, new Set([slug]), 'pending')
      return
    }
  }
  selectKey(slug, presetKey(slug, n), new Set([slug]), action)
  await runPreset(slug, n, action)
}

async function runPreset(slug: string, n: number, action: 'recall' | 'store') {
  busy.value = presetKey(slug, n)
  error.value = null
  failures.value = []
  const api = cameraApi(slug)
  try {
    if (action === 'recall') await api.presetRecall(n)
    else await api.presetStore(n)
  } catch (err) {
    error.value = err
  } finally {
    busy.value = null
    if (action === 'recall') live.request(slug, api, ptzfParts)
    queryClient.invalidateQueries({ queryKey: presetsKey(slug) })
  }
}

async function storePreset(slug: string, n: number) {
  const ok =
    !confirmChanges.value ||
    (await confirm({
      title: `Store Preset ${n} on ${camName(slug)}?`,
      description: "Saves the camera's current position, zoom and focus, replacing what preset " + n + ' held.',
      confirmLabel: 'Store',
    }))
  if (ok) await presetOp(slug, n, 'store')
}

// Keypad 1–9 do what clicking (tap) or holding (2s) the active camera's preset
// button does: the same highlight, Confirm? and Protect? queueing.
usePresetKeys(toRef(() => props.active), {
  recall: (slug, n) => presetOp(slug, n, 'recall'),
  store: storePreset,
})
const presetHeld = (slug: string, n: number) =>
  press.holding.value === presetKey(slug, n) || (presetKeyHeld.value?.slug === slug && presetKeyHeld.value.n === n)

const presetHandlers = (slug: string) => (n: number) =>
  press.bind(presetKey(slug, n), { short: () => presetOp(slug, n, 'recall'), long: () => storePreset(slug, n) })

// Presets a column already has as named single-camera buttons: not listed twice.
const namedPresets = (buttons: BroadcastButton[]) =>
  buttons.map((b) => b.shots[0]?.preset).filter((p): p is number => p != null)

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
    dropKey(keyOf(bt))
    for (const [k, v] of Object.entries(selected)) if (v.key === keyOf(bt)) delete selected[k]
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
      <label class="flex items-center gap-1.5 text-sm">
        <Checkbox v-model="includePresets" />
        Presets?
      </label>
      <label v-if="includePresets" class="flex items-center gap-1.5 text-sm">
        <Checkbox v-model="fullPresets" />
        Full?
      </label>
      <label
        v-if="broadcast.atem_switcher"
        class="flex items-center gap-1.5 text-sm"
        title="Presses on the live camera wait until the switcher takes it off program"
      >
        <Checkbox v-model="protectLive" />
        Protect?
      </label>
      <Button size="sm" :variant="editing ? 'default' : 'outline'" @click="editing = !editing">
        {{ editing ? 'Done' : 'Edit Buttons' }}
      </Button>
    </div>

    <p v-if="!broadcast.buttons.length && !editing" class="muted text-sm">
      No buttons yet. Choose <strong>Edit buttons</strong> to add shots for one camera, or scenes that move several.
    </p>

    <!-- Single-camera buttons: a column per camera, in tile order. Each column is a
         subgrid over three shared rows (name, named buttons, presets), so the preset
         sections start at the same height across a line of columns. -->
    <div class="grid grid-cols-1 gap-x-4 gap-y-2 sm:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]">
      <div v-for="col in columns" :key="col.camera.slug" class="row-span-3 grid grid-rows-subgrid">
        <h4 class="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          <span class="truncate">{{ col.camera.name }}</span>
          <TallyBadge :slug="col.camera.slug" />
        </h4>
        <div class="flex flex-col gap-2">
          <ShotButtonItem
            v-for="(bt, i) in col.buttons"
            :key="bt.id"
            :button="bt"
            :editing="editing"
            :selected="selectionOf(bt)"
            :busy="busy === keyOf(bt)"
            :holding="press.holding.value === keyOf(bt)"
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
          <p v-if="!col.buttons.length && !editing && !includePresets" class="muted text-xs">No buttons</p>
          <Button v-if="editing" variant="outline" size="sm" class="border-dashed" @click="openEditor(null, col.camera.slug)">
            <Plus /> Add
          </Button>
        </div>
        <div class="mb-2">
          <PresetColumnButtons
            v-if="includePresets && !editing"
            :slug="col.camera.slug"
            :full="fullPresets"
            :exclude="namedPresets(col.buttons)"
            :selected-for="(n) => presetSelection(col.camera.slug, n)"
            :holding-for="(n) => presetHeld(col.camera.slug, n)"
            :busy-for="(n) => busy === presetKey(col.camera.slug, n)"
            :handlers-for="presetHandlers(col.camera.slug)"
          />
        </div>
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
          :busy="busy === keyOf(bt)"
          :holding="press.holding.value === keyOf(bt)"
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
          <Plus /> Add Scene
        </Button>
      </div>
    </div>

    <p v-if="!editing && broadcast.buttons.length" class="muted text-xs">
      Click to recall; hold 2s to store where the cameras are now.
      <template v-if="protectLive && broadcast.atem_switcher">
        Protect?: presses on the live camera wait (yellow; orange for a scene) until it's off program; click again to
        cancel.
      </template>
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
