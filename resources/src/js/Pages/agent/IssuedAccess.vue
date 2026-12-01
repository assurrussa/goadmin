<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { Link, usePage } from '@inertiajs/vue3'
import { ArrowLeft, Cable, Clock, KeyRound, ShieldCheck } from 'lucide-vue-next'
import McpAccessDiagnosis from '@/components/agent/McpAccessDiagnosis.vue'
import { operationAppearance, type OperationPolicy } from '@/components/agent/operationPresentation'
import AppHead from '@/components/layout/AppHead.vue'
import AppButton from '@/components/ui/AppButton.vue'
import AppCard from '@/components/ui/AppCard.vue'
import { adminFetch, sessionCoordinator } from '@/http'
import { formatDateTime, t } from '@/i18n'

interface Connection {
  id: string
  kind: OperationPolicy | 'oauth' | ''
  shift?: boolean
  expiresAt: string
  clientId?: string
  operations?: { id: string; title: string; policy: OperationPolicy }[]
  unavailable?: number
}

interface Resource {
  path?: string
  title?: string
  available: boolean
  remote?: boolean
  connections: Connection[]
}

interface ConnectionRow {
  resource: Resource
  connection: Connection
  key: string
}

type DiagnosisOptions = InstanceType<typeof McpAccessDiagnosis>['$props']['options']
const props = defineProps<{ resources: Resource[]; diagnosis?: DiagnosisOptions }>()
const title = 'Issued MCP access'
const page = usePage()
function invalidatesInventory(state: ReturnType<typeof sessionCoordinator.getState>) {
  return (
    state === 'session_changed' ||
    state === 'reauthentication_required' ||
    state === 'access_denied'
  )
}
const inventoryCurrent = ref(!invalidatesInventory(sessionCoordinator.getState()))
function invalidateInventory() {
  inventoryCurrent.value = false
}
watch(
  () =>
    (page.props?.adminSessionMaintenance as { sessionEpoch?: string } | undefined)?.sessionEpoch,
  invalidateInventory,
  { flush: 'sync' },
)
const unsubscribe = sessionCoordinator.subscribe((state) => {
  if (invalidatesInventory(state)) invalidateInventory()
})
onBeforeUnmount(unsubscribe)
const heading = ref<HTMLElement>()
const settled = ref(new Set<string>())
const pending = ref(new Set<string>())
const failed = ref(new Set<string>())
const message = ref('')
const groupAppearance = {
  remote: { label: 'Remote connections', icon: Cable },
  shift: { label: 'Shift access', icon: Clock },
  individual: { label: 'Individual access', icon: KeyRound },
} as const

function connectionKey(path: string | undefined, id: string) {
  return JSON.stringify([path ?? '', id])
}

function describeID(key: string) {
  return 'issued-connection-' + encodeURIComponent(key)
}

const groups = computed(() => {
  if (!inventoryCurrent.value) return []
  const rows: Record<keyof typeof groupAppearance, ConnectionRow[]> = {
    remote: [],
    shift: [],
    individual: [],
  }
  for (const resource of props.resources) {
    for (const connection of resource.connections) {
      const key = connectionKey(resource.path, connection.id)
      if (settled.value.has(key)) continue
      const group =
        connection.kind === 'oauth' ? 'remote' : connection.shift ? 'shift' : 'individual'
      rows[group].push({ resource, connection, key })
    }
  }
  return (['remote', 'shift', 'individual'] as const)
    .filter((group) => rows[group].length)
    .map((group) => ({ key: group, rows: rows[group], ...groupAppearance[group] }))
})

function entryTitle(resource: Resource, connection: Connection) {
  return connection.kind === 'oauth' && connection.clientId
    ? connection.clientId
    : t(resource.title || resource.path || 'MCP check: Connection details unavailable')
}

const diagnosisConnections = computed(() =>
  groups.value.flatMap((group) =>
    group.rows.map(({ resource, connection, key }) => ({
      ref: key,
      path: resource.path ?? '',
      id: connection.id,
      transport: group.key,
      title: entryTitle(resource, connection),
      expiresAt: connection.expiresAt,
    })),
  ),
)

async function revoke(path: string | undefined, id: string, event: MouseEvent) {
  const key = connectionKey(path, id)
  if (pending.value.has(key) || settled.value.has(key)) return

  const button = event.currentTarget as HTMLButtonElement
  const restoreFocus = button === document.activeElement
  const row = button.closest('li[data-issued-connection]')
  const neighbours = [row?.nextElementSibling, row?.previousElementSibling]
  pending.value.add(key)
  failed.value.delete(key)
  message.value = ''
  try {
    const response = await adminFetch('/agent-connections/revoke', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ path: path ?? '', connectionId: id }),
      redirect: 'error',
      mode: 'same-origin',
    })
    if (!response.ok) throw new Error('Could not revoke the connection')
    settled.value.add(key)
    message.value = 'Access closed.'
  } catch {
    failed.value.add(key)
  } finally {
    pending.value.delete(key)
  }

  await nextTick()
  if (
    restoreFocus &&
    (document.activeElement === button || document.activeElement === document.body)
  ) {
    const next = neighbours
      .map((item) => item?.querySelector<HTMLButtonElement>('button:not(:disabled)'))
      .find((item) => item?.isConnected)
    const target = button.isConnected ? button : (next ?? heading.value)
    target?.focus()
  }
}
</script>

<template>
  <AppHead :title="t(title)" />
  <div class="mx-auto min-w-0 max-w-4xl space-y-5">
    <header class="space-y-3">
      <Link href="/agent-connections" class="goadmin-link inline-flex items-center gap-1.5 text-sm">
        <ArrowLeft class="size-4" aria-hidden="true" />
        {{ t('Agent connections') }}
      </Link>
      <div class="flex min-w-0 items-start gap-3">
        <span
          aria-hidden="true"
          class="grid size-11 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary sm:size-12"
        >
          <ShieldCheck class="size-5 sm:size-6" />
        </span>
        <div class="min-w-0 space-y-1">
          <h1
            ref="heading"
            tabindex="-1"
            class="text-2xl font-semibold leading-tight text-text-primary"
          >
            {{ t(title) }}
          </h1>
          <p class="max-w-[62ch] text-sm text-text-secondary">
            {{
              t(
                'Review active MCP connections, their permissions and expiry. Revoke a connection to close its access.',
              )
            }}
          </p>
        </div>
      </div>
    </header>

    <a v-if="!inventoryCurrent" href="/agent-connections/access" class="goadmin-link underline">{{
      t('MCP check: Refresh connections')
    }}</a>
    <p
      v-if="inventoryCurrent"
      role="status"
      :class="{ 'sr-only': !message }"
      class="text-sm text-text-secondary"
    >
      {{ message ? t(message) : '' }}
    </p>
    <AppCard
      v-if="inventoryCurrent && !groups.length && !diagnosis?.unavailable"
      class="p-5 text-sm text-text-secondary"
    >
      {{ t('No active MCP connections.') }}
    </AppCard>
    <section
      v-for="group in groups"
      :key="group.key"
      :aria-labelledby="'issued-group-' + group.key"
    >
      <AppCard class="overflow-hidden">
        <h2
          :id="'issued-group-' + group.key"
          class="flex items-center gap-2 border-b border-border-primary bg-secondary/55 px-4 py-2.5 text-sm font-semibold text-text-primary sm:px-5"
        >
          <component
            :is="group.icon"
            class="size-4 shrink-0 text-text-secondary"
            aria-hidden="true"
          />
          {{ t(group.label) }}
        </h2>
        <ul class="divide-y divide-border-primary">
          <li
            v-for="{ resource, connection, key } in group.rows"
            :key="key"
            data-issued-connection
            class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-2 px-4 py-3.5 sm:px-5"
          >
            <div class="min-w-0 space-y-2 [overflow-wrap:anywhere]">
              <div class="space-y-0.5">
                <h3 :id="describeID(key)" class="text-sm font-semibold text-text-primary">
                  {{ entryTitle(resource, connection) }}
                </h3>
                <p class="text-xs text-text-secondary">
                  {{ t('Expires') }}
                  <time :datetime="connection.expiresAt">{{
                    formatDateTime(connection.expiresAt)
                  }}</time>
                </p>
              </div>
              <span
                v-if="connection.kind && connection.kind !== 'oauth'"
                :class="operationAppearance[connection.kind].tone"
                class="inline-flex max-w-full items-center gap-1.5 rounded-md px-2 py-1 text-xs font-semibold leading-snug"
              >
                <component
                  :is="operationAppearance[connection.kind].icon"
                  class="size-3.5 shrink-0"
                  aria-hidden="true"
                />
                {{ t(operationAppearance[connection.kind].label) }}
              </span>
              <ul v-if="connection.operations?.length" class="space-y-1.5">
                <li
                  v-for="operation in connection.operations"
                  :key="operation.id"
                  class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-sm text-text-primary"
                >
                  <span>{{ t(operation.title || operation.id) }}</span>
                  <span
                    :class="operationAppearance[operation.policy].tone"
                    class="inline-flex max-w-full items-center gap-1.5 rounded-md px-2 py-0.5 text-xs font-semibold leading-snug"
                  >
                    <component
                      :is="operationAppearance[operation.policy].icon"
                      class="size-3.5 shrink-0"
                      aria-hidden="true"
                    />
                    {{ t(operationAppearance[operation.policy].label) }}
                  </span>
                </li>
              </ul>
              <p v-if="connection.unavailable" class="text-xs text-text-secondary">
                {{
                  t('Permissions no longer available: {count}', '', {
                    count: connection.unavailable,
                  })
                }}
              </p>
              <p
                v-else-if="!resource.available && connection.kind !== 'oauth'"
                class="text-xs text-text-secondary"
              >
                {{ t('Access unavailable') }}
              </p>
            </div>
            <AppButton
              size="sm"
              variant="outline"
              :loading="pending.has(key)"
              :aria-describedby="describeID(key)"
              @click="revoke(resource.path, connection.id, $event)"
            >
              {{ t('Revoke') }}
            </AppButton>
            <p v-if="failed.has(key)" role="alert" class="col-span-full text-sm text-error">
              {{ t('Reload this page to check connection status.') }}
            </p>
          </li>
        </ul>
      </AppCard>
    </section>
    <McpAccessDiagnosis
      v-if="inventoryCurrent && diagnosis"
      :options="diagnosis"
      :connections="diagnosisConnections"
    />
  </div>
</template>
