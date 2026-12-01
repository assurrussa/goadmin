<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { Link } from '@inertiajs/vue3'
import {
  Cable,
  CircleHelp,
  Eye,
  LockKeyhole,
  Network,
  Pencil,
  Plug,
  TriangleAlert,
} from 'lucide-vue-next'
import AppHead from '@/components/layout/AppHead.vue'
import PermissionTemplates from '@/components/agent/PermissionTemplates.vue'
import AppButton from '@/components/ui/AppButton.vue'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'
import { adminFetch } from '@/http'
import { formatDateTime, t } from '@/i18n'

interface Resource {
  path: string
  title?: string
  description?: string
  available: boolean
  confirmed?: boolean
  remote?: boolean
  operationId?: string
  group?: string
  version?: string
  scope?: string
  policy?: 'read' | 'confirmed' | 'delegated'
  permissions?: string[]
  tools?: { name: string; description: string; fields?: string[] }[]
  connections: {
    id: string
    kind: 'read' | 'confirmed' | 'delegated' | 'oauth'
    expiresAt: string
    shift?: boolean
  }[]
}

const props = defineProps<{ resources: Resource[]; shiftAvailable?: boolean; remoteURL?: string }>()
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
const hasAvailable = computed(() => visible.value.some((card) => card.available))
const catalogGroupLabels = new Map([
  ['products', 'Products'],
  ['product-events', 'Products'],
  ['requests', 'Requests'],
])
const accessAppearance = {
  read: { icon: Eye, tone: 'bg-info/10 text-info' },
  confirmed: { icon: TriangleAlert, tone: 'bg-warning/10 text-warning' },
  delegated: { icon: Pencil, tone: 'bg-error/10 text-error' },
} as const
const groups = computed(() => {
  const byGroup = new Map<
    string,
    {
      label: string
      items: { card: Resource; policy: keyof typeof accessAppearance; href?: string }[]
    }
  >()
  for (const card of visible.value) {
    const declared = card.available ? card.group?.trim() : undefined
    // Display aliases leave operation identities and saved permissions untouched.
    const label =
      card.available && card.operationId === 'starter.product-unpublish'
        ? 'Products'
        : declared && (catalogGroupLabels.get(declared.toLowerCase()) ?? declared)
    const key = card.remote ? 'remote' : label ? `operation:${label}` : 'other'
    const group = byGroup.get(key) ?? {
      label: card.remote ? 'Remote connections' : label || 'Other connections',
      items: [],
    }
    group.items.push({
      card,
      policy: card.policy ?? (card.confirmed ? 'confirmed' : 'read'),
      href: connectHref(card),
    })
    byGroup.set(key, group)
  }
  return Array.from(byGroup, ([key, group]) => ({ key, ...group }))
})

const exporting = ref(false)
const revoking = ref(new Set<string>())
const failedRevocations = ref(new Set<string>())
const title = ref<HTMLElement>()
const error = ref('')
const message = ref('')
const detailsPath = ref('')
const detailsOpen = ref(false)
const details = computed(() => visible.value.find((card) => card.path === detailsPath.value))
const detailsBody = ref<HTMLElement>()
let detailsTrigger: HTMLElement | null = null

watch(details, (card) => {
  if (!card) detailsOpen.value = false
})

function resourceTitle(card: Resource) {
  return t(card.title || card.path)
}

function detailsLabel(card: Resource) {
  return t('Details for {resource}', '', { resource: resourceTitle(card) })
}

function exportLabel(card: Resource) {
  return t('Include {resource} in configuration', '', { resource: resourceTitle(card) })
}

function connectHref(card: Resource) {
  if (!card.available || card.remote) return undefined
  if (card.policy !== 'delegated') return card.path + '/connect'
  return props.shiftAvailable ? '/agent-connections/shift' : undefined
}

function connectLabel(card: Resource) {
  return t(
    card.policy === 'delegated'
      ? 'Connect {resource} for a shift'
      : 'Connect {resource} individually',
    '',
    { resource: resourceTitle(card) },
  )
}

function showDetails(card: Resource, event: MouseEvent) {
  detailsTrigger = event.currentTarget as HTMLElement
  detailsPath.value = card.path
  detailsOpen.value = true
}

function restoreDetailsFocus(event: Event) {
  event.preventDefault()
  const focusTarget = detailsTrigger?.isConnected ? detailsTrigger : title.value
  detailsTrigger = null
  focusTarget?.focus()
}

function focusDetailsBody(event: Event) {
  event.preventDefault()
  detailsBody.value?.focus()
}

function accessType(confirmed?: boolean, policy?: Resource['policy']) {
  if (policy === 'delegated') return t('Changes without per-action confirmation')
  return t(
    (policy ?? (confirmed ? 'confirmed' : 'read')) === 'confirmed'
      ? 'Operator-confirmed action'
      : 'Read access',
  )
}

function connectionType(connection: Resource['connections'][number]) {
  if (connection.kind === 'oauth') return 'OAuth'
  return t(connection.shift ? 'Shift access' : 'Individual access')
}

function resourceHeading(path: string) {
  return `agent-resource-${encodeURIComponent(path)}`
}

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

function shortConnectionID(card: Resource, id: string) {
  const suffix = id.slice(-8)
  const ambiguous = card.connections.some(
    (connection) => connection.id !== id && connection.id.endsWith(suffix),
  )
  return id.length > 12 && !ambiguous ? `…${suffix}` : id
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
  <div class="mx-auto max-w-4xl space-y-5">
    <header class="flex flex-wrap items-start justify-between gap-x-6 gap-y-4">
      <div class="flex min-w-0 items-start gap-3">
        <span
          aria-hidden="true"
          class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary sm:size-12"
        >
          <Network class="size-5 sm:size-6" />
        </span>
        <div class="max-w-[46ch] space-y-1">
          <h1 ref="title" tabindex="-1" class="text-xl font-semibold text-text-primary sm:text-2xl">
            {{ t('Agent connections') }}
          </h1>
          <p v-if="hasAvailable" class="text-sm text-text-secondary">
            {{
              t(
                shiftAvailable
                  ? 'Shift access lasts up to 8 hours and ends when you sign out.'
                  : 'Access lasts up to 15 minutes and ends when you sign out.',
              )
            }}
          </p>
        </div>
      </div>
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
    <PermissionTemplates
      :resources="cards.filter((resource) => resource.available)"
      :selected="paths"
      @select="paths = $event"
    />
    <p v-if="message" role="status">{{ t(message) }}</p>
    <p v-if="error" role="alert" class="text-error">{{ t(error) }}</p>
    <section
      v-if="remoteURL"
      aria-labelledby="agent-remote-heading"
      class="flex min-w-0 items-start gap-3 rounded-xl border border-border-primary bg-card px-4 py-3.5 sm:px-5"
    >
      <span
        aria-hidden="true"
        class="grid size-9 shrink-0 place-items-center rounded-lg bg-info/10 text-info"
      >
        <Cable class="size-4" />
      </span>
      <div class="min-w-0 space-y-1">
        <h2 id="agent-remote-heading" class="text-sm font-semibold">
          {{ t('Connect Remote MCP') }}
        </h2>
        <p class="text-sm text-text-secondary">
          {{
            t(
              'Add this address in ChatGPT or Codex CLI. The client opens GoAdmin to choose permissions.',
            )
          }}
        </p>
        <code class="block text-xs text-text-primary [overflow-wrap:anywhere]">{{
          remoteURL
        }}</code>
      </div>
    </section>
    <p v-if="hasAvailable" id="agent-export-hint" class="text-sm text-text-secondary">
      {{
        t(
          'Select operations for the configuration file. To grant access, use the code from the client.',
        )
      }}
    </p>
    <p v-if="!visible.length && !remoteURL" class="text-text-secondary">
      {{ t('No connections available.') }}
    </p>
    <TooltipProvider v-if="visible.length" :delay-duration="150">
      <div class="space-y-4">
        <div
          v-for="group in groups"
          :key="group.key"
          role="group"
          :aria-labelledby="`agent-group-${encodeURIComponent(group.key)}`"
          class="overflow-hidden rounded-xl border border-border-primary bg-card"
        >
          <div
            :id="`agent-group-${encodeURIComponent(group.key)}`"
            class="border-b border-border-primary bg-secondary/50 px-4 py-2.5 text-sm font-semibold text-text-primary [overflow-wrap:anywhere] sm:px-5"
          >
            {{ t(group.label) }}
          </div>
          <div class="divide-y divide-border-primary">
            <section
              v-for="{ card, policy, href } in group.items"
              :key="card.path"
              :aria-labelledby="resourceHeading(card.path)"
              class="space-y-3 px-4 py-3.5 sm:px-5"
            >
              <div
                class="grid grid-cols-[2rem_minmax(0,1fr)_auto] items-start gap-x-2 sm:grid-cols-[2.25rem_minmax(0,1fr)_auto] sm:gap-x-3"
              >
                <div class="grid min-h-9 place-items-center">
                  <Checkbox
                    v-if="card.available"
                    class="size-6"
                    :aria-label="exportLabel(card)"
                    aria-describedby="agent-export-hint"
                    :title="exportLabel(card)"
                    :model-value="paths.includes(card.path)"
                    :disabled="exporting || (paths.length >= 32 && !paths.includes(card.path))"
                    @update:model-value="select(card.path, $event === true)"
                  />
                </div>
                <div class="flex min-w-0 items-start gap-2 sm:gap-3">
                  <Tooltip v-if="card.available">
                    <TooltipTrigger as-child>
                      <button
                        type="button"
                        :aria-label="accessType(card.confirmed, policy)"
                        class="grid size-7 shrink-0 place-items-center rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:size-9"
                        :class="accessAppearance[policy].tone"
                      >
                        <component
                          :is="accessAppearance[policy].icon"
                          class="size-4"
                          aria-hidden="true"
                        />
                      </button>
                    </TooltipTrigger>
                    <TooltipContent :collision-padding="12" class="max-w-60 whitespace-normal">
                      {{ accessType(card.confirmed, policy) }}
                    </TooltipContent>
                  </Tooltip>
                  <span
                    v-else
                    aria-hidden="true"
                    class="grid size-7 shrink-0 place-items-center rounded-lg bg-secondary text-text-secondary sm:size-9"
                  >
                    <component :is="card.remote ? Cable : LockKeyhole" class="size-4" />
                  </span>
                  <div class="min-w-0 space-y-1 pt-1">
                    <h2
                      :id="resourceHeading(card.path)"
                      class="text-sm font-semibold leading-snug text-text-primary [overflow-wrap:anywhere]"
                    >
                      {{ resourceTitle(card) }}
                    </h2>
                    <p
                      v-if="card.remote || !card.available || card.description"
                      class="text-sm text-text-secondary [overflow-wrap:anywhere]"
                    >
                      {{
                        card.remote
                          ? t('Revoke this OAuth grant to end access before it expires.')
                          : card.available
                            ? t(card.description || '')
                            : t('Access unavailable')
                      }}
                    </p>
                  </div>
                </div>
                <div
                  data-agent-catalog-actions
                  class="grid gap-1.5 md:grid-cols-[6.75rem_6.75rem] md:gap-2"
                >
                  <AppButton
                    v-if="href"
                    as-child
                    size="sm"
                    variant="outline"
                    class="size-9 px-0 md:col-start-1 md:w-full md:px-2"
                  >
                    <Link :href="href" :aria-label="connectLabel(card)" :title="connectLabel(card)">
                      <Plug class="size-4" aria-hidden="true" />
                      <span class="hidden md:inline">{{
                        t(card.policy === 'delegated' ? 'For a shift' : 'Connect')
                      }}</span>
                    </Link>
                  </AppButton>
                  <AppButton
                    size="sm"
                    variant="outline"
                    class="size-9 px-0 md:col-start-2 md:row-start-1 md:w-full md:px-2"
                    aria-haspopup="dialog"
                    :aria-label="detailsLabel(card)"
                    :title="detailsLabel(card)"
                    @click="showDetails(card, $event)"
                  >
                    <CircleHelp class="size-4" aria-hidden="true" />
                    <span class="hidden md:inline">{{ t('Details') }}</span>
                  </AppButton>
                </div>
              </div>
              <ul
                v-if="card.connections.length"
                :aria-label="t('Active connections')"
                class="divide-y divide-border-primary rounded-lg border border-border-primary"
              >
                <li v-for="connection in card.connections" :key="connection.id" class="px-3 py-1.5">
                  <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                    <div
                      :id="connectionKey(card.path, connection.id)"
                      class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 break-words text-sm"
                    >
                      <span class="font-medium">
                        {{ connectionType(connection) }}
                      </span>
                      <span
                        v-if="!card.available && connection.kind !== 'oauth'"
                        class="text-text-secondary"
                      >
                        {{ accessType(connection.kind === 'confirmed', connection.kind) }}
                      </span>
                      <span class="text-text-secondary">
                        {{ t('Expires') }}
                        <time :datetime="connection.expiresAt">{{
                          formatDateTime(connection.expiresAt)
                        }}</time>
                      </span>
                      <code
                        v-if="card.connections.length > 1"
                        class="text-xs text-text-secondary [overflow-wrap:anywhere]"
                      >
                        {{ shortConnectionID(card, connection.id) }}
                      </code>
                    </div>
                    <AppButton
                      size="sm"
                      variant="ghost"
                      :aria-describedby="`${resourceHeading(card.path)} ${connectionKey(card.path, connection.id)}`"
                      :loading="revoking.has(connectionKey(card.path, connection.id))"
                      @click="revoke(card.path, connection.id, $event)"
                    >
                      {{ t('Revoke') }}
                    </AppButton>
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
        </div>
      </div>
    </TooltipProvider>

    <Dialog v-model:open="detailsOpen">
      <DialogContent
        v-if="details"
        class="max-h-[min(85dvh,42rem)] max-w-xl grid-rows-[minmax(0,1fr)] overflow-hidden"
        @open-auto-focus="focusDetailsBody"
        @close-auto-focus="restoreDetailsFocus"
      >
        <section
          ref="detailsBody"
          :aria-label="t('Connection details')"
          tabindex="0"
          class="min-h-0 min-w-0 space-y-4 overflow-y-auto focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        >
          <DialogHeader class="pr-6 text-left">
            <DialogTitle class="leading-snug [overflow-wrap:anywhere]">
              {{ resourceTitle(details) }}
            </DialogTitle>
          </DialogHeader>
          <DialogDescription class="break-words">
            {{
              details.remote
                ? t('Revoke this OAuth grant to end access before it expires.')
                : details.available
                  ? t(details.description || '') || accessType(details.confirmed, details.policy)
                  : t('Access unavailable')
            }}
          </DialogDescription>
          <section v-if="details.permissions?.length" class="space-y-2">
            <h3 class="text-sm font-semibold">{{ t('Permissions') }}</h3>
            <ul class="flex flex-wrap gap-2">
              <li v-for="permission in details.permissions" :key="permission" class="min-w-0">
                <code class="rounded-md bg-secondary px-2 py-1 text-xs [overflow-wrap:anywhere]">
                  {{ permission }}
                </code>
              </li>
            </ul>
          </section>
          <section v-if="details.tools?.length" class="space-y-2">
            <h3 class="text-sm font-semibold">{{ t('Tools and data') }}</h3>
            <ul class="divide-y divide-border-primary rounded-lg border border-border-primary">
              <li v-for="tool in details.tools" :key="tool.name" class="space-y-1 p-3 text-sm">
                <code class="font-medium [overflow-wrap:anywhere]">{{ tool.name }}</code>
                <p v-if="tool.description" class="break-words text-text-secondary">
                  {{ t(tool.description) }}
                </p>
                <p v-if="tool.fields?.length" class="break-words text-xs text-text-secondary">
                  {{ tool.fields.join(', ') }}
                </p>
              </li>
            </ul>
          </section>
          <section v-if="details.connections.length" class="space-y-2">
            <h3 class="text-sm font-semibold">{{ t('Connection IDs') }}</h3>
            <ul class="space-y-1 text-sm text-text-secondary">
              <li
                v-for="connection in details.connections"
                :key="connection.id"
                class="flex flex-wrap gap-x-2"
              >
                <span>{{ connectionType(connection) }}</span>
                <code class="break-all">{{ connection.id }}</code>
              </li>
            </ul>
          </section>
          <div
            v-if="details.available"
            class="space-y-1 border-t border-border-primary pt-3 text-sm"
          >
            <p class="font-medium">{{ accessType(details.confirmed, details.policy) }}</p>
            <p v-if="details.policy !== 'delegated'" class="text-text-secondary">
              {{ t('Individual connections last up to 15 minutes and end when you sign out.') }}
            </p>
          </div>
        </section>
      </DialogContent>
    </Dialog>
  </div>
</template>
