<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { Link } from '@inertiajs/vue3'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
import FormInput from '@/components/form/FormInput.vue'
import AppHead from '@/components/layout/AppHead.vue'
import PermissionTemplates from '@/components/agent/PermissionTemplates.vue'
import AppButton from '@/components/ui/AppButton.vue'
import AppCard from '@/components/ui/AppCard.vue'
import { adminFetch } from '@/http'
import { formatDateTime, t } from '@/i18n'

interface Resource {
  path: string
  title?: string
  description?: string
  confirmed?: boolean
  operationId?: string
  group?: string
  version?: string
  scope?: string
  policy?: 'read' | 'confirmed' | 'delegated'
  tools?: { name: string; description?: string; fields?: string[] }[]
}

interface Verification {
  consent_id: string
  remember_client: boolean
  resources: Resource[]
  expires_at?: string
  expected_access_expires_at?: string
}

interface DecisionStatus {
  status: 'pending' | 'approved' | 'denied'
  paths?: string[]
  expires_at?: string
}

const props = withDefaults(defineProps<{ connectPath?: string }>(), {
  connectPath: '/agent-connections/shift',
})
const title = 'Connect MCP for a shift'
const shiftLimit = 'Access lasts up to 8 hours and ends when you sign out.'
const memoryOnly =
  'The client has not confirmed that it saved access. Closing it may require a new code.'

const code = ref('')
const codeForm = ref<HTMLFormElement>()
const heading = ref<HTMLElement>()
const phase = ref<'code' | 'scope' | 'approved' | 'denied' | 'unknown' | 'unavailable'>('code')
const verification = ref<Verification>()
const selected = ref<string[]>([])
const expiresAt = ref('')
const codeError = ref('')
const notice = ref('')
const busy = ref<'verify' | 'approve' | 'deny' | 'status'>()
let request: AbortController | undefined
onBeforeUnmount(() => request?.abort())

function policyOf(resource: Resource) {
  return resource.policy ?? (resource.confirmed ? 'confirmed' : 'read')
}
function policyLabel(resource: Resource) {
  switch (policyOf(resource)) {
    case 'delegated':
      return 'Changes without per-action confirmation'
    case 'confirmed':
      return 'Actions with confirmation'
    default:
      return 'Read'
  }
}
const groups = computed(() => {
  const byGroup = new Map<string, Resource[]>()
  for (const resource of verification.value?.resources ?? []) {
    const label = resource.group || policyLabel(resource)
    const group = byGroup.get(label) ?? []
    group.push(resource)
    byGroup.set(label, group)
  }
  return Array.from(byGroup, ([label, resources]) => ({ label, resources }))
})
const selectedResources = computed(
  () => verification.value?.resources.filter(({ path }) => selected.value.includes(path)) ?? [],
)

function select(path: string, checked: boolean) {
  if (checked && !selected.value.includes(path)) selected.value = [...selected.value, path]
  if (!checked) selected.value = selected.value.filter((selectedPath) => selectedPath !== path)
}

async function focusStage() {
  await nextTick()
  if (phase.value === 'code') codeForm.value?.querySelector('input')?.focus()
  else heading.value?.focus()
}

function reset() {
  phase.value = 'code'
  code.value = ''
  codeError.value = ''
  notice.value = ''
  expiresAt.value = ''
  verification.value = undefined
  selected.value = []
  void focusStage()
}

function post(action: string, body: object, signal: AbortSignal) {
  return adminFetch(`${props.connectPath}/${action}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(body),
    cache: 'no-store',
    mode: 'same-origin',
    redirect: 'error',
    handlesTransportFailure: true,
    signal,
  })
}

function verificationError(status: number) {
  if (status === 400 || status === 404 || status === 410 || status === 422) {
    return 'The code is invalid, expired or already used.'
  }
  if (status === 403) return 'This request is unavailable to your current sign-in.'
  if (status === 409) return 'Available access changed. Get a new code from your MCP client.'
  if (status === 429) return 'Too many attempts. Wait a moment before trying again.'
  return 'Could not check the connection code. Try again.'
}

async function verifyCode(value: string, signal: AbortSignal, consentID?: string) {
  const response = await post('verify', { code: value, consent_id: consentID }, signal)
  signal.throwIfAborted()
  if (!response.ok) return verificationError(response.status)
  const data: Verification = await response.json()
  signal.throwIfAborted()
  if (
    typeof data?.consent_id !== 'string' ||
    !data.consent_id ||
    (consentID !== undefined && data.consent_id !== consentID) ||
    !Array.isArray(data.resources) ||
    !data.resources.every(
      (resource) =>
        typeof resource?.path === 'string' &&
        (resource.policy === undefined ||
          ['read', 'confirmed', 'delegated'].includes(resource.policy)) &&
        (resource.policy !== 'delegated' || (resource.operationId && resource.version)),
    )
  ) {
    return verificationError(0)
  }
  selected.value =
    verification.value?.consent_id === data.consent_id
      ? selected.value.filter((path) => {
          const before = verification.value?.resources.find((r) => r.path === path)
          const after = data.resources.find((r) => r.path === path)
          return (
            before &&
            after &&
            policyOf(before) === policyOf(after) &&
            before.operationId === after.operationId &&
            before.version === after.version &&
            before.scope === after.scope
          )
        })
      : []
  verification.value = data
  return ''
}

async function verify() {
  if (busy.value || phase.value !== 'code') return
  codeError.value = ''
  const value = code.value.trim().toUpperCase()
  if (!/^[A-Z2-7]{5}-[A-Z2-7]{5}$/.test(value)) {
    codeError.value = 'Use the format ABCDE-FGHIJ.'
    void focusStage()
    return
  }
  code.value = value
  busy.value = 'verify'
  request = new AbortController()
  const { signal } = request
  try {
    codeError.value = await verifyCode(value, signal)
    if (!codeError.value) {
      phase.value = 'scope'
      notice.value = ''
    }
  } catch {
    if (!signal.aborted) codeError.value = verificationError(0)
  } finally {
    busy.value = undefined
  }
  if (!signal.aborted) void focusStage()
}

async function applyStatus(response: Response, signal: AbortSignal) {
  if (!response.ok) return undefined
  const data: DecisionStatus = await response.json()
  signal.throwIfAborted()
  if (data.status === 'pending') return data.status
  if (data.status === 'approved') {
    if (typeof data.expires_at !== 'string' || !Array.isArray(data.paths)) {
      return undefined
    }
    if (Number.isNaN(Date.parse(data.expires_at))) return undefined
    expiresAt.value = data.expires_at
    selected.value = data.paths
  } else if (data.status !== 'denied') {
    return undefined
  }
  notice.value = ''
  code.value = ''
  phase.value = data.status
  return data.status
}

async function reconcile(consentID: string, signal: AbortSignal) {
  try {
    const response = await adminFetch(
      `${props.connectPath}/status/${encodeURIComponent(consentID)}`,
      {
        method: 'GET',
        headers: { Accept: 'application/json' },
        cache: 'no-store',
        mode: 'same-origin',
        redirect: 'error',
        retrySafeRead: true,
        handlesTransportFailure: true,
        signal,
      },
    )
    signal.throwIfAborted()
    if (response.status === 403 || response.status === 404 || response.status === 410) {
      phase.value = 'unavailable'
      code.value = ''
      return
    }
    switch (await applyStatus(response, signal)) {
      case 'approved':
      case 'denied':
        return
      case 'pending': {
        const previous = verification.value?.resources.map(({ path }) => path) ?? []
        const error = await verifyCode(code.value, signal, consentID)
        // The earlier decision may commit while the resource list is
        // refreshed. Keep the result lookup available if verification fails.
        if (error) break
        const current = verification.value?.resources ?? []
        const changed =
          current.length !== previous.length || current.some(({ path }) => !previous.includes(path))
        notice.value = changed
          ? 'Available access changed. Review your selection before continuing.'
          : 'This request is still awaiting your decision.'
        phase.value = 'scope'
        return
      }
    }
  } catch {
    if (signal.aborted) return
  }
  phase.value = 'unknown'
  notice.value = 'Could not check the result. Try checking this request again.'
}

async function decide(decision: 'approve' | 'deny') {
  const consentID = verification.value?.consent_id
  if (busy.value || phase.value !== 'scope' || !consentID) return
  if (decision === 'approve' && !selected.value.length) return
  busy.value = decision
  notice.value = ''
  request = new AbortController()
  const { signal } = request
  const delegated = selectedResources.value
    .filter((r) => r.policy === 'delegated')
    .map((r) => r.operationId)
  const body =
    decision === 'approve'
      ? { consent_id: consentID, paths: selected.value, ...(delegated.length ? { delegated } : {}) }
      : { consent_id: consentID }
  try {
    const response = await post(decision, body, signal).catch(() => undefined)
    if (signal.aborted) return
    if (response) {
      const state = await applyStatus(response, signal).catch(() => undefined)
      if (state === 'approved' || state === 'denied') return
    }
    if (!signal.aborted) await reconcile(consentID, signal)
  } finally {
    busy.value = undefined
    if (!signal.aborted) void focusStage()
  }
}

async function checkResult() {
  const consentID = verification.value?.consent_id
  if (busy.value || phase.value !== 'unknown' || !consentID) return
  busy.value = 'status'
  notice.value = ''
  request = new AbortController()
  const { signal } = request
  await reconcile(consentID, signal)
  busy.value = undefined
  if (!signal.aborted) void focusStage()
}
</script>

<template>
  <AppHead :title="t(title)" />
  <div class="min-w-0 max-w-5xl space-y-5 [overflow-wrap:anywhere]">
    <header class="space-y-2">
      <Link href="/agent-connections" class="goadmin-link text-sm">
        {{ t('Agent connections') }}
      </Link>
      <h1 class="text-2xl font-semibold text-text-primary">{{ t(title) }}</h1>
      <p v-if="phase === 'code'" class="text-text-secondary">{{ t(shiftLimit) }}</p>
    </header>

    <AppCard v-if="phase === 'code'" class="max-w-lg p-5 sm:p-6">
      <form
        ref="codeForm"
        class="space-y-4"
        :aria-busy="busy === 'verify'"
        @submit.prevent="verify"
      >
        <FormInput
          v-model="code"
          name="code"
          label="Connection code"
          help-text="Enter the one-time code shown in your MCP client."
          autocomplete="off"
          autocapitalize="characters"
          :spellcheck="false"
          placeholder="ABCDE-FGHIJ"
          :error="codeError"
          :disabled="busy === 'verify'"
          :required="true"
          class="font-mono tracking-wide"
          @update:model-value="codeError = ''"
        />
        <p class="sr-only" role="alert">{{ t(codeError) }}</p>
        <AppButton type="submit" :loading="busy === 'verify'" :disabled="!code.trim()">
          {{ t('Verify code') }}
        </AppButton>
      </form>
    </AppCard>

    <div
      v-else-if="phase === 'scope'"
      class="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]"
    >
      <AppCard class="min-w-0 space-y-5 p-5 sm:p-6">
        <h2 ref="heading" tabindex="-1" class="text-lg font-semibold">
          {{ t('Choose which access to allow') }}
        </h2>
        <PermissionTemplates
          v-if="verification"
          :resources="verification.resources"
          :selected="selected"
          :disabled="!!busy"
          @select="selected = $event"
        />
        <p v-if="!groups.length" role="alert" class="text-sm text-text-secondary">
          {{ t('There is no available access for this request.') }}
        </p>
        <p v-else-if="notice" role="alert" class="text-sm text-text-secondary">{{ t(notice) }}</p>
        <fieldset
          v-for="group in groups"
          :key="group.label"
          :disabled="!!busy"
          class="min-w-0 space-y-3"
        >
          <legend class="font-semibold">{{ t(group.label) }}</legend>
          <FormCheckbox
            v-if="group.resources.length > 1"
            :label="t('Select all in this group')"
            :model-value="group.resources.every((r) => selected.includes(r.path))"
            @update:model-value="
              (checked) => group.resources.forEach((r) => select(r.path, checked))
            "
          />
          <div
            v-for="resource in group.resources"
            :key="resource.path"
            :data-operation-path="resource.path"
            class="space-y-2 rounded-lg border border-border-primary p-3"
          >
            <FormCheckbox
              :label="resource.title || resource.path"
              :help-text="resource.description"
              :model-value="selected.includes(resource.path)"
              :disabled="!!busy"
              @update:model-value="select(resource.path, $event)"
            />
            <p v-if="policyOf(resource) === 'delegated'" class="text-sm font-medium">
              {{ t('Changes without per-action confirmation') }}
            </p>
            <p v-else-if="policyOf(resource) === 'confirmed'" class="text-sm text-text-secondary">
              {{ t('Each proposal requires your confirmation in this browser.') }}
            </p>
            <p v-if="resource.scope" class="text-sm text-text-secondary">{{ t(resource.scope) }}</p>
            <details v-if="resource.tools?.length" class="text-sm">
              <summary class="cursor-pointer text-text-secondary">
                {{ t('Tools and data') }}
              </summary>
              <ul class="mt-2 space-y-2 text-text-secondary">
                <li v-for="tool in resource.tools" :key="tool.name" class="break-words">
                  <code class="break-all">{{ tool.name }}</code>
                  <p v-if="tool.description">{{ t(tool.description) }}</p>
                  <p v-if="tool.fields?.length">{{ tool.fields.join(', ') }}</p>
                </li>
              </ul>
            </details>
          </div>
        </fieldset>
      </AppCard>

      <aside class="min-w-0" :aria-label="t('Access summary')">
        <AppCard class="space-y-4 p-5">
          <h2 class="font-semibold">{{ t('Access summary') }}</h2>
          <p v-if="groups.length" class="text-sm text-text-secondary" role="status">
            {{
              selectedResources.length
                ? t('Permissions selected: {count}', '', { count: selectedResources.length })
                : t('No resources selected.')
            }}
          </p>
          <ul v-if="selectedResources.length" class="list-inside list-disc space-y-1 text-sm">
            <li v-for="resource in selectedResources" :key="resource.path">
              {{ t(resource.title || resource.path) }}
              <span v-if="resource.policy === 'delegated'">
                · {{ t('Changes without per-action confirmation') }}</span
              >
            </li>
          </ul>
          <dl class="space-y-3 text-sm">
            <div v-if="selectedResources.length && verification?.expected_access_expires_at">
              <dt class="text-text-secondary">{{ t('Estimated access expiry') }}</dt>
              <dd class="mt-1">
                <time :datetime="verification.expected_access_expires_at">{{
                  formatDateTime(verification.expected_access_expires_at)
                }}</time>
              </dd>
            </div>
            <div v-if="verification?.expires_at">
              <dt class="text-text-secondary">{{ t('Code expires at') }}</dt>
              <dd class="mt-1">
                <time :datetime="verification.expires_at">{{
                  formatDateTime(verification.expires_at)
                }}</time>
              </dd>
            </div>
          </dl>
          <p v-if="groups.length" class="text-sm text-text-secondary">
            {{ t(shiftLimit) }}
          </p>
          <p v-if="verification?.remember_client === false" class="text-sm text-text-secondary">
            {{ t(memoryOnly) }}
          </p>
          <div class="space-y-2">
            <AppButton
              full-width
              class="min-h-10 whitespace-normal"
              :loading="busy === 'approve'"
              :disabled="!!busy || !selected.length"
              @click="decide('approve')"
            >
              {{ t('Allow selected access') }}
            </AppButton>
            <AppButton
              full-width
              class="min-h-10 whitespace-normal"
              variant="secondary"
              :loading="busy === 'deny'"
              :disabled="!!busy"
              @click="decide('deny')"
            >
              {{ t('Deny request') }}
            </AppButton>
          </div>
        </AppCard>
      </aside>
    </div>

    <AppCard v-else class="max-w-lg space-y-3 p-5 sm:p-6">
      <div v-if="phase === 'approved'" role="status" class="space-y-2">
        <h2 ref="heading" tabindex="-1" class="text-lg font-semibold">
          {{ t('Shift access granted.') }}
        </h2>
        <template v-if="selected.length">
          <p>
            {{ t('Expires') }} <time :datetime="expiresAt">{{ formatDateTime(expiresAt) }}</time>
          </p>
          <p class="text-sm text-text-secondary">
            {{ t('Access granted: {count}', '', { count: selected.length }) }}
          </p>
          <p>{{ t('Return to the MCP client and follow its next step.') }}</p>
          <p v-if="verification?.remember_client === false" class="text-sm text-text-secondary">
            {{ t(memoryOnly) }}
          </p>
        </template>
        <p v-else>
          {{ t('All access granted by this request has already been revoked.') }}
        </p>
      </div>
      <div v-else-if="phase === 'denied'" role="status" class="space-y-2">
        <h2 ref="heading" tabindex="-1" class="text-lg font-semibold">
          {{ t('Shift access denied.') }}
        </h2>
        <p>
          {{ t('To request access again, restart the MCP client after it receives the denial.') }}
        </p>
      </div>
      <template v-else-if="phase === 'unknown'">
        <h2 ref="heading" tabindex="-1" class="text-lg font-semibold">
          {{ t('Check the consent result') }}
        </h2>
        <p v-if="notice" role="alert" class="text-sm text-text-secondary">{{ t(notice) }}</p>
        <div class="flex flex-wrap gap-2">
          <AppButton variant="secondary" :loading="busy === 'status'" @click="checkResult">
            {{ t('Check result') }}
          </AppButton>
          <AppButton variant="ghost" :disabled="Boolean(busy)" @click="reset">
            {{ t('Enter a new code') }}
          </AppButton>
        </div>
      </template>
      <template v-else>
        <h2 ref="heading" tabindex="-1" class="text-lg font-semibold">
          {{ t('This connection request is no longer available.') }}
        </h2>
        <p>{{ t('Check active connections or get a new code from your MCP client.') }}</p>
        <AppButton variant="secondary" @click="reset">{{ t('Enter a new code') }}</AppButton>
      </template>
    </AppCard>
  </div>
</template>
