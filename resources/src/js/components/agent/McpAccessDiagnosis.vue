<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { usePage } from '@inertiajs/vue3'
import { Stethoscope } from 'lucide-vue-next'
import { operationAppearance, type OperationPolicy } from '@/components/agent/operationPresentation'
import AppButton from '@/components/ui/AppButton.vue'
import AppCard from '@/components/ui/AppCard.vue'
import { adminFetch, sessionCoordinator } from '@/http'
import { formatDateTime, t } from '@/i18n'

type Transport = 'remote' | 'shift' | 'individual'

interface Operation {
  id: string
  title: string
  policy: OperationPolicy
  transports: Transport[]
  proof: string
}

interface DiagnosisOptions {
  operations: Operation[]
  transports: Transport[]
  unavailable?: boolean
}

interface ConnectionChoice {
  ref: string
  path: string
  id: string
  transport: Transport
  title: string
  expiresAt: string
}

const props = defineProps<{ options: DiagnosisOptions; connections: ConnectionChoice[] }>()
const page = usePage()
const transport = ref<Transport | ''>(props.options.transports[0] ?? '')
const selection = ref('')
const term = ref('')
const operation = ref('')
const result = ref<Diagnosis>()
const blocked = ref(new Set<string>())
const busy = ref(false)
const failure = ref(false)
let request: AbortController | undefined

const transports = {
  remote: 'Remote connections',
  shift: 'Shift access',
  individual: 'Individual access',
} as const

const availabilityLabels = {
  available:
    'MCP check: The server permits this operation. Access to a particular record is checked when the client calls it.',
  not_granted: 'MCP check: This connection was not granted the operation.',
  permission_denied:
    'MCP check: This operation is unavailable to your current role or is no longer listed.',
  consent_stale: 'MCP check: This operation changed since access was granted.',
  check_unavailable: 'MCP check: The server could not check access right now.',
  selection_unavailable: 'MCP check: Refresh the operation list to check this selection.',
} as const

const connectionLabels = {
  not_found: 'MCP check: No active connection found.',
  expired: 'MCP check: This connection expired.',
  revoked: 'MCP check: This connection was revoked.',
} as const

const nextLabels = {
  refresh_operations: 'MCP check: Refresh operations',
  connect_remote:
    'MCP check: Request consent again from your Remote MCP client and select this operation.',
  connect_shift: 'MCP check: Enter a new shift connection code and select this operation.',
  connect_individual: 'MCP check: Connect to this resource from Agent connections.',
  check_role:
    'MCP check: Ask the administrator who manages your role to check your current permissions and the operation.',
  check_client:
    'MCP check: If the problem continues, refresh the tool list or restart the client connection.',
} as const

interface Diagnosis {
  connection: keyof typeof connectionLabels | 'active' | 'not_checked'
  availability: keyof typeof availabilityLabels | 'not_checked'
  policy?: OperationPolicy
  next?: keyof typeof nextLabels | 'retry'
  checkedAt: string
}

const connectionChoices = computed(() =>
  props.connections.filter((item) => item.transport === transport.value),
)
const connection = computed(() =>
  connectionChoices.value.find((item) => item.ref === selection.value),
)
const visibleOperations = computed(() => {
  const search = term.value.trim().toLocaleLowerCase()
  const selectedTransport = transport.value
  if (!selectedTransport) return []
  return props.options.operations.filter(
    (item) =>
      item.transports.includes(selectedTransport) &&
      !blocked.value.has(selectedTransport + ':' + item.id) &&
      t(item.title).toLocaleLowerCase().includes(search),
  )
})
const selectedOperation = computed(() =>
  visibleOperations.value.find((item) => item.id === operation.value),
)
const canCheck = computed(
  () => selectedOperation.value && (!connectionChoices.value.length || connection.value),
)
const status = computed(() => {
  const value = result.value
  if (!value) return ''
  if (value.availability !== 'not_checked') return availabilityLabels[value.availability] ?? ''
  if (value.connection === 'active' || value.connection === 'not_checked') return ''
  return connectionLabels[value.connection] ?? ''
})
const next = computed(() => {
  const code = result.value?.next
  return code && code !== 'retry' ? nextLabels[code] : ''
})
const nextHref = computed(() => {
  switch (result.value?.next) {
    case 'refresh_operations':
      return '/agent-connections/access'
    case 'connect_shift':
      return '/agent-connections/shift'
    case 'connect_individual':
      return '/agent-connections'
    default:
      return ''
  }
})

function clearResult() {
  request?.abort()
  request = undefined
  busy.value = false
  result.value = undefined
  failure.value = false
}

function clearSession() {
  clearResult()
  selection.value = ''
  term.value = ''
  operation.value = ''
  blocked.value.clear()
}

watch([transport, selection, term, operation], clearResult, { flush: 'sync' })
watch(
  transport,
  () => {
    selection.value = ''
    term.value = ''
    operation.value = ''
  },
  { flush: 'sync' },
)
watch(
  () =>
    (page.props?.adminSessionMaintenance as { sessionEpoch?: string } | undefined)?.sessionEpoch,
  clearSession,
  { flush: 'sync' },
)
watch(
  () => props.options,
  () => {
    clearSession()
    if (!props.options.transports.some((item) => item === transport.value))
      transport.value = props.options.transports[0] ?? ''
  },
)
watch(connectionChoices, (choices) => {
  if (selection.value && !choices.some((item) => item.ref === selection.value)) selection.value = ''
})

const unsubscribe = sessionCoordinator.subscribe((state) => {
  if (
    state === 'session_changed' ||
    state === 'reauthentication_required' ||
    state === 'access_denied'
  ) {
    clearSession()
  }
})
onBeforeUnmount(() => {
  unsubscribe()
  clearResult()
})

async function check() {
  const operationChoice = selectedOperation.value
  if (!operationChoice || !canCheck.value || busy.value) return
  clearResult()
  const controller = new AbortController()
  const fence = sessionCoordinator.commandFence()
  request = controller
  busy.value = true
  try {
    const response = await adminFetch('/agent-connections/access/diagnose', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        transport: transport.value,
        path: transport.value === 'remote' ? '' : (connection.value?.path ?? ''),
        connectionId: connection.value?.id ?? '',
        operationId: operationChoice.id,
        proof: operationChoice.proof,
      }),
      redirect: 'error',
      cache: 'no-store',
      handlesTransportFailure: true,
      signal: controller.signal,
    })
    if (!response.ok) throw new Error('MCP access check failed')
    const data: Diagnosis = await response.json()
    sessionCoordinator.assertCommandFence(fence)
    if (request !== controller) return
    result.value = data
    if (data.availability === 'permission_denied' || data.availability === 'selection_unavailable')
      blocked.value.add(transport.value + ':' + operation.value)
  } catch {
    if (request === controller) {
      const now = sessionCoordinator.commandFence()
      if (now.epoch === fence.epoch && now.generation === fence.generation) failure.value = true
    }
  } finally {
    if (request === controller) {
      request = undefined
      busy.value = false
    }
  }
}
</script>

<template>
  <AppCard class="space-y-4 p-4 sm:p-5">
    <div class="flex min-w-0 gap-3">
      <span
        aria-hidden="true"
        class="grid size-9 shrink-0 place-items-center rounded-lg bg-info/10 text-info"
      >
        <Stethoscope class="size-4" />
      </span>
      <div class="min-w-0">
        <h2 class="font-semibold text-text-primary">
          {{ t('MCP check: Check operation access') }}
        </h2>
        <p class="text-sm text-text-secondary">
          {{
            t(
              'MCP check: Choose a connection and the operation you want your client to use. This checks access available in your current sign-in.',
            )
          }}
        </p>
      </div>
    </div>
    <p v-if="options.unavailable" role="alert" class="text-sm text-error">
      {{ t('MCP check: The server could not check access right now.') }}
      <a class="goadmin-link underline" href="/agent-connections/access">{{
        t('MCP check: Check again')
      }}</a>
    </p>
    <form v-if="options.transports.length" class="space-y-3" @submit.prevent="check">
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="min-w-0 space-y-1 text-sm">
          <span class="block font-medium">{{ t('MCP check: Connection type') }}</span>
          <select
            v-model="transport"
            class="w-full rounded-md border border-border-primary bg-card p-2"
          >
            <option v-for="kind in options.transports" :key="kind" :value="kind">
              {{ t(transports[kind]) }}
            </option>
          </select>
        </label>
        <label class="min-w-0 space-y-1 text-sm">
          <span class="block font-medium">{{ t('MCP check: Connection') }}</span>
          <select
            v-model="selection"
            class="w-full rounded-md border border-border-primary bg-card p-2"
          >
            <option value="">
              {{
                t(
                  connectionChoices.length
                    ? 'MCP check: Choose a connection'
                    : 'MCP check: No connection selected',
                )
              }}
            </option>
            <option v-for="(item, index) in connectionChoices" :key="item.ref" :value="item.ref">
              {{ item.title }} · {{ formatDateTime(item.expiresAt) }} · {{ index + 1 }}
            </option>
          </select>
        </label>
        <label class="min-w-0 space-y-1 text-sm">
          <span class="block font-medium">{{ t('MCP check: Find an operation') }}</span>
          <input
            v-model="term"
            type="search"
            class="w-full rounded-md border border-border-primary bg-card p-2"
          />
        </label>
        <label class="min-w-0 space-y-1 text-sm">
          <span class="block font-medium">{{ t('MCP check: Operation') }}</span>
          <select
            v-model="operation"
            class="w-full rounded-md border border-border-primary bg-card p-2"
          >
            <option value="">{{ t('MCP check: Choose an operation') }}</option>
            <option v-for="item in visibleOperations" :key="item.id" :value="item.id">
              {{ t(item.title) }}
            </option>
          </select>
        </label>
      </div>
      <p v-if="!visibleOperations.length && !result" class="text-sm text-text-secondary">
        {{ t('MCP check: No matching operations are visible for this connection type.') }}
      </p>
      <AppButton type="submit" size="sm" variant="outline" :disabled="!canCheck" :loading="busy">
        {{ t(result || failure ? 'MCP check: Check again' : 'MCP check: Check access') }}
      </AppButton>
    </form>
    <div
      v-if="result || failure"
      role="status"
      class="space-y-1 rounded-lg border border-border-primary p-3 text-sm"
    >
      <p class="font-medium">
        {{ t(failure ? 'MCP check: The server could not check access right now.' : status) }}
      </p>
      <p v-if="result?.policy && operationAppearance[result.policy]" class="text-text-secondary">
        {{ t(operationAppearance[result.policy].label) }}
      </p>
      <p v-if="next" class="text-text-secondary">
        <a v-if="nextHref" :href="nextHref" class="goadmin-link underline">{{ t(next) }}</a>
        <template v-else>{{ t(next) }}</template>
      </p>
      <a
        v-if="result?.availability === 'permission_denied'"
        href="/agent-connections/access"
        class="goadmin-link underline"
        >{{ t('MCP check: Refresh operations') }}</a
      >
      <p v-if="result?.checkedAt" class="text-xs text-text-secondary">
        {{ t('MCP check: Checked') }}
        <time :datetime="result.checkedAt">{{ formatDateTime(result.checkedAt) }}</time>
      </p>
    </div>
  </AppCard>
</template>
