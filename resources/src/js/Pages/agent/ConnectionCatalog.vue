<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { Link } from '@inertiajs/vue3'
import AppHead from '@/components/layout/AppHead.vue'
import AppBadge from '@/components/ui/AppBadge.vue'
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
  connections: { id: string; kind: 'read' | 'confirmed'; expiresAt: string; shift?: boolean }[]
}

const props = defineProps<{ resources: Resource[]; shiftAvailable?: boolean }>()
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
const exporting = ref(false)
const revoking = ref(new Set<string>())
const failedRevocations = ref(new Set<string>())
const title = ref<HTMLElement>()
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
  if (exporting.value || !paths.value.length || paths.value.length > 32) return
  exporting.value = true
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
    exporting.value = false
  }
}

function connectionKey(path: string, id: string) {
  return `agent-connection-${encodeURIComponent(path)}-${encodeURIComponent(id)}`
}

async function revoke(path: string, id: string, event: MouseEvent) {
  const key = connectionKey(path, id)
  if (revoking.value.has(key)) return
  const button = event.currentTarget as HTMLButtonElement | null
  const restoreFocus = button === document.activeElement
  const row = button?.closest('li')
  const neighbours = [row?.nextElementSibling, row?.previousElementSibling]

  revoking.value.add(key)
  failedRevocations.value.delete(key)
  error.value = message.value = ''
  try {
    await post('/agent-connections/revoke', { path, connectionId: id })
    const current = cards.value.find((card) => card.path === path)
    if (current)
      current.connections = current.connections.filter((connection) => connection.id !== id)
    message.value = 'Access closed.'
  } catch {
    failedRevocations.value.add(key)
  } finally {
    revoking.value.delete(key)
  }

  await nextTick()
  if (
    restoreFocus &&
    (document.activeElement === button || document.activeElement === document.body)
  ) {
    const next = neighbours
      .map((item) => item?.querySelector<HTMLButtonElement>('button:not(:disabled)'))
      .find((item) => item?.isConnected)
    const focusTarget = button?.isConnected ? button : (next ?? title.value)
    focusTarget?.focus()
  }
}
</script>

<template>
  <AppHead :title="t('Agent connections')" />
  <div class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 ref="title" tabindex="-1" class="text-xl font-semibold text-text-primary">
        {{ t('Agent connections') }}
      </h1>
      <div class="flex flex-wrap gap-2">
        <AppButton v-if="shiftAvailable" as-child>
          <Link href="/agent-connections/shift">{{ t('Connect MCP for a shift') }}</Link>
        </AppButton>
        <AppButton
          :variant="shiftAvailable ? 'secondary' : 'primary'"
          :loading="exporting"
          :disabled="!paths.length"
          @click="exportConfig"
        >
          {{ t('Export client configuration') }}
        </AppButton>
      </div>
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
          {{
            t(
              shiftAvailable
                ? 'Individual connections last up to 15 minutes and end when you sign out.'
                : 'Access lasts up to 15 minutes and ends when you sign out.',
            )
          }}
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
            :disabled="exporting || (paths.length >= 32 && !paths.includes(card.path))"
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
          class="rounded-lg border border-border-primary px-3 py-2"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div :id="connectionKey(card.path, connection.id)" class="min-w-0 space-y-1">
              <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                <AppBadge v-if="connection.shift" variant="outline">
                  {{ t('Shift access') }}
                </AppBadge>
                <AppBadge :variant="connection.kind === 'confirmed' ? 'warning' : 'secondary'">
                  {{
                    t(connection.kind === 'confirmed' ? 'Operator-confirmed action' : 'Read access')
                  }}
                </AppBadge>
                <span class="text-sm text-text-secondary">
                  {{ t('Expires') }}
                  <time :datetime="connection.expiresAt">{{
                    formatDateTime(connection.expiresAt)
                  }}</time>
                </span>
              </div>
              <code class="break-all text-xs text-text-secondary">{{ connection.id }}</code>
            </div>
            <AppButton
              variant="secondary"
              :aria-describedby="connectionKey(card.path, connection.id)"
              :loading="revoking.has(connectionKey(card.path, connection.id))"
              @click="revoke(card.path, connection.id, $event)"
              >{{ t('Revoke') }}</AppButton
            >
          </div>
          <p
            v-if="failedRevocations.has(connectionKey(card.path, connection.id))"
            role="alert"
            class="mt-2 text-sm text-error"
          >
            {{ t('Reload this page to check connection status.') }}
          </p>
        </li>
      </ul>
    </section>
  </div>
</template>
