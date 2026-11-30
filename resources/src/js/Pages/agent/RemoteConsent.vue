<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import PermissionTemplates from '@/components/agent/PermissionTemplates.vue'
import FormCheckbox from '@/components/form/FormCheckbox.vue'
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
  policy: 'read' | 'delegated'
  version: string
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
const groups = computed(() => {
  const byGroup = new Map<string, Operation[]>()
  for (const operation of props.operations) {
    const list = byGroup.get(operation.group) ?? []
    list.push(operation)
    byGroup.set(operation.group, list)
  }
  return Array.from(byGroup, ([name, operations]) => ({ name, operations }))
})

function select(id: string, checked: boolean) {
  if (checked) selected.value = [...new Set([...selected.value, id])]
  else selected.value = selected.value.filter((operationID) => operationID !== id)
}

async function decide(decline: boolean) {
  if (busy.value || (!decline && !selected.value.length)) return
  busy.value = true
  error.value = ''
  try {
    const response = await adminFetch(props.submitURL, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({
        intent: props.intent,
        operations: selected.value,
        offline: props.offlineAvailable && offline.value,
        decline,
      }),
      cache: 'no-store',
      redirect: 'error',
      mode: 'same-origin',
      handlesTransportFailure: true,
      signal: controller.signal,
    })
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
  <div class="mx-auto max-w-3xl space-y-4 p-4 sm:p-6">
    <h1 class="text-2xl font-semibold">{{ t(title) }}</h1>
    <p class="break-all text-text-secondary">{{ clientID }}</p>
    <AppCard class="space-y-4 p-5">
      <h2 class="text-lg font-semibold">{{ t('Choose which access to allow') }}</h2>
      <p class="text-sm text-text-secondary">
        {{ t('Remote access lasts up to 8 hours and can continue after you sign out.') }}
      </p>
      <PermissionTemplates
        :resources="resources"
        :selected="selected"
        :disabled="busy"
        @select="selected = $event"
      />
      <p v-if="!groups.length" role="status" class="text-text-secondary">
        {{ t('There is no available access for this request.') }}
      </p>
      <fieldset v-for="group in groups" :key="group.name" :disabled="busy" class="space-y-2">
        <legend class="font-semibold">{{ t(group.name) }}</legend>
        <div v-for="operation in group.operations" :key="operation.id" class="space-y-1">
          <FormCheckbox
            :label="t(operation.title || operation.id)"
            :help-text="t(operation.description)"
            :model-value="selected.includes(operation.id)"
            @update:model-value="select(operation.id, $event)"
          />
          <p v-if="operation.policy === 'delegated'" class="text-sm font-medium">
            {{ t('Changes without per-action confirmation') }}
          </p>
          <p v-if="operation.scope" class="text-sm text-text-secondary">{{ t(operation.scope) }}</p>
        </div>
      </fieldset>
      <FormCheckbox
        v-if="offlineAvailable"
        v-model="offline"
        :disabled="busy"
        :label="t('Allow the client to refresh access')"
      />
      <p v-if="error" role="alert" class="text-sm text-text-secondary">{{ t(error) }}</p>
      <div class="flex flex-wrap gap-2">
        <AppButton :disabled="busy || !selected.length" @click="decide(false)">{{
          t('Allow access')
        }}</AppButton>
        <AppButton variant="secondary" :disabled="busy" @click="decide(true)">{{
          t('Deny access')
        }}</AppButton>
      </div>
    </AppCard>
  </div>
</template>
