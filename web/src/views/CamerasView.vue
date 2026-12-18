<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { confirm } from '@arkangle/govue-web'
import PageHeader from '@arkangle/govue-web/components/PageHeader.vue'
import QueryState from '@arkangle/govue-web/components/QueryState.vue'
import MutationError from '@arkangle/govue-web/components/MutationError.vue'
import IconButton from '@arkangle/govue-web/components/IconButton.vue'
import { Button } from '@arkangle/govue-web/ui/button'
import { Badge } from '@arkangle/govue-web/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@arkangle/govue-web/ui/table'
import { deleteCamera, listCameras } from '@/lib/api'
import type { Camera } from '@/types'

const queryClient = useQueryClient()
const router = useRouter()

// A click anywhere on a row opens the camera, like its Control button; clicks on
// the row's own links and buttons, or while selecting text, keep their behaviour.
function openRow(e: MouseEvent, cam: Camera) {
  if ((e.target as Element).closest('a, button')) return
  if (window.getSelection()?.toString()) return
  router.push(`/cameras/${cam.slug}`)
}
const cameras = useQuery({ queryKey: ['cameras'], queryFn: listCameras })

const remove = useMutation({
  mutationFn: (slug: string) => deleteCamera(slug),
  onSettled: () => queryClient.invalidateQueries({ queryKey: ['cameras'] }),
})

async function onDelete(cam: Camera) {
  const ok = await confirm({
    title: `Delete ${cam.name}?`,
    description: `This removes ${cam.slug} from the registry. The camera itself is not changed.`,
    confirmLabel: 'Delete',
    destructive: true,
  })
  if (ok) remove.mutate(cam.slug)
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="Cameras">
      <template #actions>
        <Button as-child>
          <RouterLink to="/cameras/new">Add Camera</RouterLink>
        </Button>
      </template>
    </PageHeader>

    <MutationError :error="remove.error.value" fallback="Could not delete the camera." />

    <QueryState
      :data="cameras.data.value"
      :pending="cameras.isPending.value"
      :error="cameras.error.value"
      fallback="Could not load cameras."
    >
      <template #default="{ data }">
        <p v-if="!data.length" class="muted">
          No cameras yet. <RouterLink to="/cameras/new" class="link">Add one</RouterLink>.
        </p>
        <Table v-else>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Slug</TableHead>
              <TableHead>Host</TableHead>
              <TableHead>Framing</TableHead>
              <TableHead class="text-right">Address</TableHead>
              <TableHead class="hidden md:table-cell">Description</TableHead>
              <TableHead class="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="cam in data" :key="cam.slug" class="cursor-pointer" @click="openRow($event, cam)">
              <TableCell class="font-medium">
                <RouterLink :to="`/cameras/${cam.slug}`" class="link">{{ cam.name }}</RouterLink>
              </TableCell>
              <TableCell class="font-mono text-xs">{{ cam.slug }}</TableCell>
              <TableCell class="font-mono text-xs">{{ cam.host }}:{{ cam.port }}</TableCell>
              <TableCell><Badge variant="outline">{{ cam.framing }}</Badge></TableCell>
              <TableCell class="num text-right">{{ cam.address }}</TableCell>
              <TableCell class="muted hidden max-w-64 truncate md:table-cell">{{ cam.description }}</TableCell>
              <TableCell>
                <div class="flex justify-end gap-1">
                  <IconButton label="Control" icon="play" variant="primary" :to="`/cameras/${cam.slug}`" />
                  <IconButton label="Edit" icon="edit" :to="{ path: `/cameras/${cam.slug}/edit`, query: { from: 'list' } }" />
                  <IconButton
                    label="Delete"
                    icon="delete"
                    variant="danger"
                    :disabled="remove.isPending.value"
                    @click="onDelete(cam)"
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
