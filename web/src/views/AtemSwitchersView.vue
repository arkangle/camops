<script setup lang="ts">
// The saved ATEM switchers. Each broadcast uses at most one of them.
import { useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Button } from '@arkangle/govue-web/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@arkangle/govue-web/ui/table'
import { deleteSwitcher, listSwitchers } from '@/lib/api'
import type { AtemSwitcher } from '@/types'

const queryClient = useQueryClient()
const router = useRouter()
const switchers = useQuery({ queryKey: ['switchers'], queryFn: listSwitchers, refetchInterval: 5000 })

function openRow(e: MouseEvent, s: AtemSwitcher) {
  if ((e.target as Element).closest('a, button')) return
  if (window.getSelection()?.toString()) return
  router.push(`/atem/${s.id}`)
}

const remove = useMutation({
  mutationFn: (id: number) => deleteSwitcher(id),
  onSettled: () => {
    queryClient.invalidateQueries({ queryKey: ['switchers'] })
    queryClient.invalidateQueries({ queryKey: ['broadcast'] })
  },
})

async function onDelete(s: AtemSwitcher) {
  const ok = await confirm({
    title: `Delete ${s.name}?`,
    description: 'camops disconnects from it. Broadcasts that use it are left without a switcher.',
    confirmLabel: 'Delete',
    destructive: true,
  })
  if (ok) remove.mutate(s.id)
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="Switchers">
      <template #subtitle>ATEM switchers that decide which camera is live. Each broadcast picks one, or none.</template>
      <template #actions>
        <Button as-child>
          <RouterLink to="/atem/new">Add Switcher</RouterLink>
        </Button>
      </template>
    </PageHeader>

    <MutationError :error="remove.error.value" fallback="Could not delete the switcher." />

    <QueryState
      :data="switchers.data.value"
      :pending="switchers.isPending.value"
      :error="switchers.error.value"
      fallback="Could not load the switchers."
    >
      <template #default="{ data }">
        <p v-if="!data.length" class="muted">
          No switchers yet. <RouterLink to="/atem/new" class="link">Add one</RouterLink>.
        </p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Address</TableHead>
              <TableHead>Status</TableHead>
              <TableHead class="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="s in data" :key="s.id" class="cursor-pointer" @click="openRow($event, s)">
              <TableCell class="font-medium">
                <RouterLink :to="`/atem/${s.id}`" class="link">{{ s.name }}</RouterLink>
              </TableCell>
              <TableCell class="font-mono text-xs">{{ s.host }}:{{ s.port }}</TableCell>
              <TableCell>
                <span class="flex items-center gap-2 text-sm">
                  <span class="size-2 rounded-full" :class="s.connected ? 'bg-success' : 'bg-destructive'" />
                  <template v-if="s.connected">{{ s.product }}</template>
                  <span v-else class="muted">Not connected</span>
                </span>
              </TableCell>
              <TableCell>
                <div class="flex justify-end gap-1">
                  <IconButton label="Edit" icon="edit" :to="`/atem/${s.id}`" />
                  <IconButton
                    label="Delete"
                    icon="delete"
                    variant="danger"
                    :disabled="remove.isPending.value"
                    @click="onDelete(s)"
                  />
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </template>
    </QueryState>
  </div>
</template>
