<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Button } from '@arkangle/govue-web/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@arkangle/govue-web/ui/table'
import { deleteBroadcast, listBroadcasts } from '@/lib/api'
import type { BroadcastSummary } from '@/types'

const queryClient = useQueryClient()
const router = useRouter()
const broadcasts = useQuery({ queryKey: ['broadcasts'], queryFn: listBroadcasts })

const remove = useMutation({
  mutationFn: (id: number) => deleteBroadcast(id),
  onSettled: () => queryClient.invalidateQueries({ queryKey: ['broadcasts'] }),
})

async function onDelete(b: BroadcastSummary) {
  const ok = await confirm({
    title: `Delete ${b.name}?`,
    description: 'Removes the broadcast and its buttons. Cameras and their presets are not changed.',
    confirmLabel: 'Delete',
    destructive: true,
  })
  if (ok) remove.mutate(b.id)
}

// A click anywhere on a row opens the broadcast, except on its own links and buttons.
function openRow(e: MouseEvent, b: BroadcastSummary) {
  if ((e.target as Element).closest('a, button')) return
  if (window.getSelection()?.toString()) return
  router.push(`/broadcasts/${b.id}`)
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="Broadcasts">
      <template #actions>
        <Button as-child>
          <RouterLink to="/broadcasts/new">New Broadcast</RouterLink>
        </Button>
      </template>
    </PageHeader>

    <MutationError :error="remove.error.value" fallback="Could not delete the broadcast." />

    <QueryState
      :data="broadcasts.data.value"
      :pending="broadcasts.isPending.value"
      :error="broadcasts.error.value"
      fallback="Could not load broadcasts."
    >
      <template #default="{ data }">
        <p v-if="!data.length" class="muted">
          No broadcasts yet. <RouterLink to="/broadcasts/new" class="link">Create one</RouterLink> to control several
          cameras from one screen.
        </p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead class="text-right">Cameras</TableHead>
              <TableHead class="hidden md:table-cell">Description</TableHead>
              <TableHead class="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="b in data" :key="b.id" class="cursor-pointer" @click="openRow($event, b)">
              <TableCell class="font-medium">
                <RouterLink :to="`/broadcasts/${b.id}`" class="link">{{ b.name }}</RouterLink>
              </TableCell>
              <TableCell class="num text-right">{{ b.camera_count }}</TableCell>
              <TableCell class="muted hidden max-w-64 truncate md:table-cell">{{ b.description }}</TableCell>
              <TableCell>
                <div class="flex justify-end gap-1">
                  <IconButton label="Open" icon="play" variant="primary" :to="`/broadcasts/${b.id}`" />
                  <IconButton
                    label="Edit"
                    icon="edit"
                    :to="{ path: `/broadcasts/${b.id}/edit`, query: { from: 'list' } }"
                  />
                  <IconButton
                    label="Delete"
                    icon="delete"
                    variant="danger"
                    :disabled="remove.isPending.value"
                    @click="onDelete(b)"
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
