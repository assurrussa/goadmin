<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import AgentAccessHeader from '@/components/agent/AgentAccessHeader.vue'
import OperationPermissionList from '@/components/agent/OperationPermissionList.vue'
import PermissionTemplates from '@/components/agent/PermissionTemplates.vue'
import type { OperationPolicy } from '@/components/agent/operationPresentation'
import { Checkbox } from '@/components/ui/checkbox'
import AppHead from '@/components/layout/AppHead.vue'
import AppButton from '@/components/ui/AppButton.vue'
import AppCard from '@/components/ui/AppCard.vue'
import { adminFetch } from '@/http'
import { t } from '@/i18n'

interface Operation {
  id: string
  title: string
  description: string
  group: string
  scope: string
  policy: OperationPolicy
  version: string
  tools?: { name: string; description?: string; fields?: string[] }[]
}

const props = defineProps<{
  intent: string
  submitURL: string
  clientID: string
  operations: Operation[]
  offlineAvailable: boolean
}>()
const title = 'Connect Remote MCP'
const selected = ref<string[]>([])
const offline = ref(false)
const busy = ref(false)
const expired = ref(false)
const controlsDisabled = computed(() => busy.value || expired.value)
const error = ref('')
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())

const resources = computed(() =>
  props.operations.map((operation) => ({
    ...operation,
    path: operation.id,
    operationId: operation.id,
  })),
)
const selectedOperations = computed(() =>
  resources.value.filter((operation) => selected.value.includes(operation.path)),
)

function select(id: string, checked: boolean) {
  if (checked) selected.value = [...new Set([...selected.value, id])]
  else selected.value = selected.value.filter((operationID) => operationID !== id)
}

async function decide(decline: boolean) {
  if (controlsDisabled.value || (!decline && !selectedOperations.value.length)) return
  busy.value = true
  error.value = ''
  try {
    const response = await adminFetch(props.submitURL, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({
        intent: props.intent,
        operations: selectedOperations.value.map(({ id }) => id),
        offline: props.offlineAvailable && offline.value,
        decline,
      }),
      cache: 'no-store',
      redirect: 'error',
      mode: 'same-origin',
      // The consent document suppresses callback referrers. Its same-origin POST still needs a real Origin.
      referrerPolicy: 'strict-origin',
      handlesTransportFailure: true,
      signal: controller.signal,
    })
    if (response.status === 403) {
      if (!controller.signal.aborted) {
        expired.value = true
        error.value =
          'This connection request is no longer available. Start a new connection in your MCP client.'
      }
      return
    }
    if (!response.ok) throw new Error('Consent response failed')
    const result: { redirect: string } = await response.json()
    window.location.assign(result.redirect)
  } catch {
    if (!controller.signal.aborted) {
      error.value = 'Could not confirm the connection. Check your access and try again.'
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppHead :title="t(title)" />
  <div class="mx-auto min-w-0 max-w-5xl space-y-5 [overflow-wrap:anywhere]">
    <AgentAccessHeader
      mode="remote"
      :title="title"
      description="Remote access lasts up to 8 hours and can continue after you sign out."
    >
      <p class="flex flex-wrap items-center gap-x-2 gap-y-1 pt-1 text-xs text-text-secondary">
        {{ t('MCP client') }}
        <code class="min-w-0 rounded-md bg-secondary px-2 py-1 font-medium text-text-primary">
          {{ clientID }}
        </code>
      </p>
    </AgentAccessHeader>

    <div class="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <AppCard class="min-w-0 space-y-4 p-4 sm:p-5">
        <h2 class="text-lg font-semibold text-text-primary">
          {{ t('Choose which access to allow') }}
        </h2>
        <PermissionTemplates
          transport="remote"
          :resources="resources"
          :selected="selected"
          :disabled="controlsDisabled"
          @select="selected = $event"
        />
        <p v-if="!resources.length" role="status" class="text-sm text-text-secondary">
          {{ t('There is no available access for this request.') }}
        </p>
        <OperationPermissionList
          v-else
          :operations="resources"
          :selected="selected"
          confirmation-help="Each proposal must be approved in GoAdmin by the administrator who granted access."
          group-selection
          :disabled="controlsDisabled"
          @select="select"
        />
      </AppCard>

      <aside class="min-w-0" :aria-label="t('Access summary')">
        <AppCard class="min-w-0 space-y-4 p-4 sm:p-5">
          <h2 class="font-semibold text-text-primary">{{ t('Access summary') }}</h2>
          <p role="status" class="text-sm text-text-secondary">
            {{
              selectedOperations.length
                ? t('Permissions selected: {count}', '', { count: selectedOperations.length })
                : t('No resources selected.')
            }}
          </p>
          <ul
            v-if="selectedOperations.length"
            class="list-inside list-disc space-y-1 text-sm text-text-primary"
          >
            <li v-for="operation in selectedOperations" :key="operation.id">
              {{ t(operation.title || operation.id) }}
            </li>
          </ul>
          <div
            v-if="offlineAvailable"
            class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5 rounded-lg border border-border-primary bg-secondary/40 p-3"
          >
            <Checkbox
              id="remote-consent-offline"
              aria-describedby="remote-consent-offline-description"
              :model-value="offline"
              :disabled="controlsDisabled"
              class="mt-0.5 size-5"
              @update:model-value="offline = $event === true"
            />
            <div class="min-w-0 space-y-1">
              <label
                for="remote-consent-offline"
                class="flex cursor-pointer items-start gap-1.5 text-sm font-semibold leading-snug text-text-primary"
              >
                <RefreshCw
                  class="mt-0.5 size-3.5 shrink-0 text-text-secondary"
                  aria-hidden="true"
                />
                {{ t('Allow the client to refresh access') }}
              </label>
              <p
                id="remote-consent-offline-description"
                class="text-xs leading-relaxed text-text-secondary"
              >
                {{
                  t(
                    'The client can renew its short-lived token without asking for consent again until this access expires or is revoked.',
                  )
                }}
              </p>
            </div>
          </div>
          <p
            v-if="error"
            role="alert"
            class="rounded-lg border border-error/30 bg-error/10 p-3 text-sm text-error"
          >
            {{ t(error) }}
          </p>
          <div class="space-y-2">
            <AppButton
              full-width
              class="min-h-10 whitespace-normal"
              :loading="busy"
              :disabled="controlsDisabled || !selectedOperations.length"
              @click="decide(false)"
            >
              {{ t('Allow access') }}
            </AppButton>
            <AppButton
              full-width
              variant="secondary"
              class="min-h-10 whitespace-normal"
              :disabled="controlsDisabled"
              @click="decide(true)"
            >
              {{ t('Deny access') }}
            </AppButton>
          </div>
        </AppCard>
      </aside>
    </div>
  </div>
</template>
