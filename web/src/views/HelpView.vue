<script setup lang="ts">
// Keyboard keys: what each does and where, the rules for camera select keys,
// and each broadcast's camera keys.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQueries, useQuery } from '@tanstack/vue-query'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import { Card } from '@arkangle/govue-web/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@arkangle/govue-web/ui/table'
import { getBroadcast, listBroadcasts } from '@/lib/api'
import { keyLabel } from '@/lib/cameraKeys'

type Row = { keys: string[]; action: string; note?: string }

const cameraRows: Row[] = [
  { keys: ['←', '→', '↑', '↓'], action: 'Pan and tilt', note: 'Hold to move, release to stop.' },
  {
    keys: ['-', '_'],
    action: 'Down: zoom out, focus near, iris close, shutter slower, gain, bright, exp comp, R or B gain down',
    note: 'Drives what the "-/+ keys" dropdown picks (Zoom by default). Zoom and Focus: hold to move, release to stop. The others (Iris, Shutter, Gain, Bright, Exp Comp, R Gain, B Gain): one step per press; holding repeats.',
  },
  {
    keys: ['=', '+'],
    action: 'Up: zoom in, focus far, iris open, shutter faster, gain, bright, exp comp, R or B gain up',
    note: 'As for -. Focus needs manual focus (f); Iris needs Manual or Iris Priority exposure and Shutter needs Manual or Shutter Priority, Gain needs Manual and Bright needs Bright exposure, Exp Comp needs any exposure mode but Manual (e); R Gain and B Gain need Manual white balance (w). Otherwise the camera refuses the step. Exp Comp only takes effect with exposure compensation on.',
  },
  { keys: ['f'], action: 'Toggle focus auto / manual', note: 'Lower case only: not with Shift or Caps Lock. Going to manual holds focus where autofocus left it.' },
  {
    keys: ['e'],
    action: 'Next exposure mode',
    note: 'Full Auto → Manual → Shutter Priority → Iris Priority → Bright, then back to Full Auto. Lower case only.',
  },
  {
    keys: ['w'],
    action: 'Next white balance mode',
    note: 'Auto → Indoor → Outdoor → One-Push → ATW → Manual, then back to Auto. Lower case only.',
  },
  {
    keys: ['Page Down', 'Page Up', 'Home'],
    action: 'Next / previous -/+ choice; Zoom',
    note: 'Page Down steps the "-/+ keys" dropdown forward (Zoom → Focus → Iris → … → B Gain → Zoom), Page Up back, and Home goes straight to Zoom. In place of scrolling the page. With Num Lock off, keypad 3, 9 and 7 are these keys. Not with Shift, Ctrl, Alt or Meta. A held move stops. Works with Protect? on, since it changes no camera.',
  },
  {
    keys: ['Keypad 1–9'],
    action: 'Recall / store a preset',
    note: 'Tap to recall that preset; with 9 preset buttons (Settings) they are laid out like the keypad, 7 8 9 on top. Hold 2s to store the current position there instead (asking first if Confirm? is ticked). Keypad only, and only with Num Lock on: with it off the keypad keys are arrows (2/4/6/8 pan and tilt) and do nothing else. Not with Shift. On a broadcast they work the active camera\'s preset buttons in the Buttons card, so with Protect? a recall on the live camera waits until it\'s off program, like a click.',
  },
]

const switcherRows: Row[] = [
  { keys: ['c'], action: 'Cut', note: 'Swaps program and preview at once.' },
  { keys: ['a'], action: 'Auto', note: "Mix transition, using the switcher's Auto frames. Not while one is running." },
  { keys: ['p'], action: 'Preview the active camera', note: "Puts the active camera's input on preview." },
]

const ruleRows: { rule: string; detail: string }[] = [
  { rule: 'Allowed', detail: 'One character (letter, digit or symbol), or a function key F1–F12. A digit key is the top-row digit only: keypad digits recall presets and never select a camera.' },
  { rule: 'Case', detail: 'Letters are case-insensitive: W and w are the same key. Shift+1 types ! and is a different key from 1.' },
  { rule: 'Unique', detail: 'Each key is used by at most one camera in a broadcast.' },
  { rule: 'Reserved', detail: '- = + _ (zoom, focus, iris, shutter), f (focus), e (exposure), w (white balance), c a p (switcher), v (Show/Hide Controls), arrows and space.' },
  { rule: 'Optional', detail: 'A camera without a key is selected by clicking its tile.' },
  { rule: 'Function keys', detail: 'Override the browser (F5 selects instead of reloading). F11 and F12 may still be taken by the browser or system first.' },
  { rule: 'Setting', detail: 'On the Edit Broadcast page: click a camera\'s Key box and press the key; Backspace or Delete clears it.' },
]

// Each broadcast's camera keys.
const list = useQuery({ queryKey: ['broadcasts'], queryFn: listBroadcasts })
const details = useQueries({
  queries: computed(() =>
    (list.data.value ?? []).map((b) => ({ queryKey: ['broadcast', b.id], queryFn: () => getBroadcast(b.id) })),
  ),
})
const broadcasts = computed(() =>
  (list.data.value ?? []).map((b, i) => ({
    id: b.id,
    name: b.name,
    cameras: details.value[i]?.data?.cameras ?? null,
  })),
)
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="Help">
      <template #subtitle>Keyboard keys on the Camera and Broadcast pages.</template>
    </PageHeader>

    <Card>
      <h3 class="text-sm font-semibold">Camera Keys</h3>
      <p class="muted text-xs">
        On a camera's page they move that camera; on a broadcast they move the active camera, shown controls or not.
        The "-/+ keys" dropdown on both pages picks what - and + drive; the choice is remembered in this browser.
      </p>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead class="w-32">Key</TableHead>
            <TableHead>Action</TableHead>
            <TableHead>Notes</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="r in cameraRows" :key="r.action">
            <TableCell>
              <kbd v-for="k in r.keys" :key="k" class="mr-1 rounded border px-1.5 font-mono text-xs">{{ k }}</kbd>
            </TableCell>
            <TableCell class="font-medium">{{ r.action }}</TableCell>
            <TableCell class="muted text-xs whitespace-normal">{{ r.note }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Card>

    <Card>
      <h3 class="text-sm font-semibold">Broadcast Keys</h3>
      <p class="muted text-xs">On a broadcast's page, as well as the camera keys above.</p>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead class="w-32">Key</TableHead>
            <TableHead>Action</TableHead>
            <TableHead>Notes</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell><span class="muted text-xs">Set per camera</span></TableCell>
            <TableCell class="font-medium">Select a camera</TableCell>
            <TableCell class="muted text-xs whitespace-normal">
              Makes it the active camera. Its key shows on its tile; see the rules and each broadcast's keys below.
            </TableCell>
          </TableRow>
          <TableRow>
            <TableCell><kbd class="mr-1 rounded border px-1.5 font-mono text-xs">v</kbd></TableCell>
            <TableCell class="font-medium">Show / Hide Controls</TableCell>
            <TableCell class="muted text-xs whitespace-normal">
              Toggles the active camera's controls below the tiles, like the button. Lower case only, not with Shift or Caps Lock.
            </TableCell>
          </TableRow>
          <TableRow v-for="r in switcherRows" :key="r.action">
            <TableCell>
              <kbd v-for="k in r.keys" :key="k" class="mr-1 rounded border px-1.5 font-mono text-xs">{{ k }}</kbd>
            </TableCell>
            <TableCell class="font-medium">{{ r.action }}</TableCell>
            <TableCell class="muted text-xs whitespace-normal">{{ r.note }} Only with a connected switcher; lower case only, not with Shift or Caps Lock.</TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <p class="muted text-xs">
        Keys are ignored while typing in a field, in a dialog, or with Ctrl, Alt or Meta held.
      </p>
      <p class="muted text-xs">
        With <span class="font-medium text-foreground">Protect?</span> ticked (Buttons card), while the active camera
        is live on the switcher, the camera keys (arrows, - +, f, e, w; not Page Up, Page Down or Home) do nothing and its controls are disabled; a
        move already running stops. Camera select keys and c, a, p still work. Button presses (and keypad preset recalls) on the live camera wait
        until it's off program. "Live" comes from the switcher state, read at the Switcher Auto-Refresh Rate; a cut made
        in camops counts at once, but one made on the switcher itself is only seen at the next read (or Refresh).
      </p>
    </Card>

    <Card>
      <h3 class="text-sm font-semibold">Camera Select Keys</h3>
      <Table>
        <TableBody>
          <TableRow v-for="r in ruleRows" :key="r.rule">
            <TableCell class="w-32 font-medium">{{ r.rule }}</TableCell>
            <TableCell class="text-sm whitespace-normal">{{ r.detail }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Card>

    <Card>
      <h3 class="text-sm font-semibold">Each Broadcast's Camera Keys</h3>
      <p v-if="list.data.value && !broadcasts.length" class="muted text-sm">No broadcasts yet.</p>
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead class="w-48">Broadcast</TableHead>
            <TableHead>Keys</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="b in broadcasts" :key="b.id">
            <TableCell class="align-top">
              <RouterLink :to="`/broadcasts/${b.id}`" class="link font-medium">{{ b.name }}</RouterLink>
            </TableCell>
            <TableCell class="whitespace-normal">
              <span v-if="!b.cameras" class="muted text-xs">Loading…</span>
              <span v-else-if="!b.cameras.some((c) => c.key)" class="muted text-xs">
                No keys set. <RouterLink :to="`/broadcasts/${b.id}/edit`" class="link">Add some</RouterLink>.
              </span>
              <span v-else class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
                <span v-for="c in b.cameras.filter((x) => x.key)" :key="c.slug">
                  <kbd class="rounded border px-1.5 font-mono text-xs">{{ keyLabel(c.key!) }}</kbd> {{ c.name }}
                </span>
              </span>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Card>
  </div>
</template>
