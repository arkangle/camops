<script setup lang="ts">
import { ref } from 'vue'
import { errorMessage } from '@arkangle/govue-web'
import { Card } from '@arkangle/govue-web/ui/card'
import { Button } from '@arkangle/govue-web/ui/button'
import { Input } from '@arkangle/govue-web/ui/input'
import type { CameraApi } from '@/lib/api'
import type { Command } from '@/lib/useCommand'

const props = defineProps<{ api: CameraApi; cmd: Command }>()

interface Entry {
  at: string
  sent: string
  reply?: string
  error?: string
}

const hex = ref('81 09 04 00 FF')
const log = ref<Entry[]>([])
const sending = ref(false)

async function send() {
  const sent = hex.value.trim()
  if (!sent) return
  sending.value = true
  const entry: Entry = { at: new Date().toLocaleTimeString(), sent }
  try {
    entry.reply = (await props.api.raw(sent)).reply || '(ack)'
  } catch (err) {
    entry.error = errorMessage(err, 'Send failed.')
  } finally {
    sending.value = false
  }
  log.value = [entry, ...log.value].slice(0, 50)
}

const system = [
  { label: 'IF Clear', run: () => props.api.ifClear() },
  { label: 'Address Set', run: () => props.api.addressSet() },
  { label: 'Cancel Socket 1', run: () => props.api.cancel(1) },
  { label: 'Cancel Socket 2', run: () => props.api.cancel(2) },
  { label: 'Reset Sequence', run: () => props.api.resetSequence() },
]
</script>

<template>
  <Card>
    <h3 class="text-sm font-semibold">Raw VISCA</h3>
    <form class="flex gap-2" @submit.prevent="send">
      <Input v-model="hex" class="font-mono" aria-label="VISCA Message (Hex)" placeholder="81 09 04 00 FF" />
      <Button type="submit" :disabled="sending">Send</Button>
    </form>
    <p class="muted text-xs">Whole message, header through FF. A second byte of 09 is sent as an inquiry.</p>
    <ul v-if="log.length" class="flex flex-col gap-1 font-mono text-xs">
      <li v-for="(e, i) in log" :key="i" class="flex flex-wrap gap-x-3">
        <span class="muted">{{ e.at }}</span>
        <span>→ {{ e.sent }}</span>
        <span v-if="e.error" class="error">✕ {{ e.error }}</span>
        <span v-else class="text-primary">← {{ e.reply }}</span>
      </li>
    </ul>
  </Card>
  <Card>
    <h3 class="text-sm font-semibold">System</h3>
    <div class="flex flex-wrap gap-2">
      <Button v-for="s in system" :key="s.label" variant="outline" size="sm" @click="cmd.run(s.run, { refresh: false })">
        {{ s.label }}
      </Button>
    </div>
  </Card>
</template>
