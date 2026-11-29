<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Link } from '@inertiajs/vue3'
import AppHead from '@/components/layout/AppHead.vue'
import AppButton from '@/components/ui/AppButton.vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import { adminFetch } from '@/http'
import { formatDateTime, t } from '@/i18n'

interface Resource {
  path: string
  title?: string
  description?: string
  available: boolean
  confirmed?: boolean
  permissions?: string[]
  tools?: { name: string; description: string; fields?: string[] }[]
  connections: { id: string; kind: 'read' | 'confirmed'; expiresAt: string }[]
}

const props = defineProps<{ resources: Resource[] }>()
const cards = ref<Resource[]>([])
const paths = ref<string[]>([])
watch(
  () => props.resources,
  (resources) => {
    cards.value = resources.map((r) => ({ ...r, connections: [...r.connections] }))
    paths.value = paths.value.filter((p) => resources.some((r) => r.path === p && r.available))
  },
  { immediate: true },
)
const visible = computed(() => cards.value.filter((r) => r.available || r.connections.length))
const busy = ref(false)
const error = ref('')
const message = ref('')

function select(path: string, checked: boolean) {
  paths.value = checked ? [...paths.value, path] : paths.value.filter((p) => p !== path)
}

async function post(path: string, body: object) {
  const response = await adminFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(body),
    redirect: 'error',
  })
  if (!response.ok) throw new Error('Connection request failed')
  return response
}

async function exportConfig() {
  if (busy.value || !paths.value.length || paths.value.length > 32) return
  busy.value = true
  error.value = message.value = ''
  try {
    const response = await post('/agent-connections/export', { paths: paths.value })
    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = 'goadmin-mcp.json'
    try {
      document.body.appendChild(link)
      link.click()
    } finally {
      link.remove()
      URL.revokeObjectURL(url)
    }
  } catch {
    error.value = 'Could not export the selected connections. Reload to check your access.'
  } finally {
    busy.value = false
  }
}

async function revoke(card: Resource, id: string) {
  if (busy.value) return
  busy.value = true
  error.value = message.value = ''
  try {
    await post('/agent-connections/revoke', { path: card.path, connectionId: id })
    card.connections = card.connections.filter((connection) => connection.id !== id)
    message.value = 'Access closed.'
  } catch {
    error.value = 'Reload this page to check connection status.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppHead :title="t('Agent connections')" />
  <main class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-xl font-semibold text-text-primary">{{ t('Agent connections') }}</h1>
      <AppButton :disabled="busy || !paths.length" @click="exportConfig">
        {{ t('Export client configuration') }}
      </AppButton>
    </header>
    <p v-if="message" role="status">{{ t(message) }}</p>
    <p v-if="error" role="alert" class="text-error">{{ t(error) }}</p>
    <p v-if="!visible.length" class="text-text-secondary">{{ t('No connections available.') }}</p>
    <section
      v-for="card in visible"
      :key="card.path"
      class="space-y-3 rounded-xl border border-border-primary bg-card p-5"
    >
      <h2 class="break-words font-semibold">{{ t(card.title || card.path) }}</h2>
      <template v-if="card.available">
        <p>{{ t(card.description || '') }}</p>
        <p v-if="card.permissions?.length" class="break-words text-sm text-text-secondary">
          {{ t('Permissions') }} · {{ card.permissions.join(', ') }}
        </p>
        <p class="text-sm text-text-secondary">
          {{ t(card.confirmed ? 'Operator-confirmed action' : 'Read access') }} ·
          {{ t('Access lasts up to 15 minutes and ends when you sign out.') }}
        </p>
        <ul class="space-y-2">
          <li v-for="tool in card.tools" :key="tool.name">
            <code class="break-all">{{ tool.name }}</code>
            <span v-if="tool.description"> — {{ t(tool.description) }}</span>
            <p v-if="tool.fields?.length" class="break-words text-sm text-text-secondary">
              {{ tool.fields.join(', ') }}
            </p>
          </li>
        </ul>
        <div class="flex flex-wrap items-center gap-4">
          <FormCheckbox
            :label="t('Include in client configuration')"
            :model-value="paths.includes(card.path)"
            :disabled="busy || (paths.length >= 32 && !paths.includes(card.path))"
            @update:model-value="select(card.path, $event)"
          />
          <Link :href="card.path + '/connect'" class="goadmin-link">{{
            t('Open connection')
          }}</Link>
        </div>
      </template>
      <ul v-if="card.connections.length" :aria-label="t('Active connections')" class="space-y-2">
        <li
          v-for="connection in card.connections"
          :key="connection.id"
          class="flex flex-wrap items-center gap-3"
        >
          <code class="break-all">{{ connection.id }}</code>
          <span>{{
            t(connection.kind === 'confirmed' ? 'Operator-confirmed action' : 'Read access')
          }}</span>
          <span
            >{{ t('Expires') }}
            <time :datetime="connection.expiresAt">{{
              formatDateTime(connection.expiresAt)
            }}</time></span
          >
          <AppButton
            variant="secondary"
            size="sm"
            :disabled="busy"
            @click="revoke(card, connection.id)"
            >{{ t('Revoke') }}</AppButton
          >
        </li>
      </ul>
    </section>
  </main>
</template>
