<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import AppButton from '@/components/ui/AppButton.vue'
import FormInput from '@/components/form/FormInput.vue'
import { adminFetch } from '@/http'
import { t } from '@/i18n'

interface Resource {
  path: string
  operationId?: string
  version?: string
  policy?: string
  scope?: string
  title?: string
}
interface SavedTemplate {
  id: string
  name: string
  operations: string[]
  changed: string[]
  unavailable: number
}
interface TemplateList {
  version: number
  templates: SavedTemplate[]
}
type Change = 'create' | 'copy' | 'rename' | 'replace' | 'delete'

const props = defineProps<{
  resources: Resource[]
  selected: string[]
  disabled?: boolean
  transport?: 'native' | 'remote'
}>()
const templatesTitle = computed(() =>
  props.transport === 'remote' ? 'Remote MCP templates' : 'Agent connection templates',
)
const templatesEndpoint = computed(() =>
  props.transport === 'remote'
    ? '/agent-connections/templates?transport=remote'
    : '/agent-connections/templates',
)
const emit = defineEmits<{ select: [paths: string[]] }>()
const data = ref<TemplateList>()
const id = ref('')
const name = ref('')
const error = ref('')
const notice = ref('')
const busy = ref(false)
const removed = ref(0)
const changed = ref<Resource[]>([])
const request = new AbortController()
onBeforeUnmount(() => request.abort())
const selectedTemplate = computed(() =>
  data.value?.templates.find((entry) => entry.id === id.value),
)
const selection = computed(() =>
  props.resources.filter((r) => r.operationId && props.selected.includes(r.path)),
)

class TemplateRequestError extends Error {}

async function fetchTemplates(change?: Change) {
  const body = change && {
    action: change,
    version: data.value?.version,
    id: change === 'create' ? undefined : id.value,
    name: ['create', 'rename', 'copy'].includes(change) ? name.value.trim() : undefined,
    operations:
      change === 'create' || change === 'replace'
        ? selection.value.map((r) => ({
            id: r.operationId,
            policy: r.policy,
            version: r.version,
            scope: r.scope ?? '',
          }))
        : undefined,
  }
  const response = await adminFetch(templatesEndpoint.value, {
    method: body ? 'POST' : 'GET',
    headers: body
      ? { 'Content-Type': 'application/json', Accept: 'application/json' }
      : { Accept: 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
    signal: request.signal,
    mode: 'same-origin',
    referrerPolicy: body && props.transport === 'remote' ? 'strict-origin' : undefined,
    cache: 'no-store',
    redirect: 'error',
    handlesTransportFailure: true,
  })
  if (response.status === 409)
    throw new TemplateRequestError(
      'The templates or permissions changed. Reload this page before saving.',
    )
  if (response.status === 422)
    throw new TemplateRequestError('Check the template name, selection and available space.')
  if (!response.ok) throw new TemplateRequestError('Could not load or save permission templates.')
  const next: TemplateList = await response.json()
  request.signal.throwIfAborted()
  return next
}

async function run(action: 'load' | 'apply' | Change) {
  if (busy.value || props.disabled) return
  busy.value = true
  error.value = notice.value = ''
  removed.value = 0
  changed.value = []
  try {
    const old = data.value
    data.value = await fetchTemplates(action === 'load' || action === 'apply' ? undefined : action)
    if (props.disabled) return
    if (action === 'apply') {
      const saved = selectedTemplate.value
      if (!saved)
        throw new TemplateRequestError(
          'The templates or permissions changed. Reload this page before saving.',
        )
      const applicable = props.resources.filter(
        (r) => r.operationId && saved.operations.includes(r.operationId),
      )
      changed.value = props.resources.filter(
        (r) => r.operationId && saved.changed.includes(r.operationId),
      )
      removed.value =
        saved.unavailable +
        saved.operations.length -
        applicable.length +
        saved.changed.length -
        changed.value.length
      emit(
        'select',
        applicable.map((r) => r.path),
      )
      notice.value = 'Template applied. Review the selected permissions.'
    } else if (action === 'create' || action === 'copy') {
      id.value =
        data.value.templates.find((item) => !old?.templates.some((entry) => entry.id === item.id))
          ?.id ?? ''
    } else if (id.value && !selectedTemplate.value) {
      id.value = ''
    }
    if (action !== 'load' && action !== 'apply') notice.value = 'Permission templates updated.'
    name.value = selectedTemplate.value?.name ?? ''
  } catch (cause) {
    if (!request.signal.aborted) {
      error.value =
        cause instanceof TemplateRequestError
          ? cause.message
          : 'Could not load or save permission templates.'
    }
  } finally {
    busy.value = false
  }
}

function toggle(event: Event) {
  if ((event.currentTarget as HTMLDetailsElement).open && !data.value) void run('load')
}
function chooseTemplate() {
  name.value = selectedTemplate.value?.name ?? ''
  changed.value = []
  removed.value = 0
  notice.value = error.value = ''
}
</script>

<template>
  <details class="space-y-3 rounded-lg border border-border-primary p-3" @toggle="toggle">
    <summary class="cursor-pointer font-medium">{{ t(templatesTitle) }}</summary>
    <p class="text-sm text-text-secondary">
      {{ t('A template fills in your selection. Confirm the client request to grant access.') }}
    </p>
    <fieldset v-if="data" class="space-y-3" :disabled="busy || disabled">
      <label v-if="data.templates.length" class="block space-y-1 text-sm">
        <span>{{ t('Saved template') }}</span>
        <select
          v-model="id"
          class="block w-full rounded-md border border-border-primary bg-card px-2 py-2"
          @change="chooseTemplate"
        >
          <option value="">{{ t('Choose a template') }}</option>
          <option v-for="entry in data.templates" :key="entry.id" :value="entry.id">
            {{ entry.name }}
          </option>
        </select>
      </label>
      <div v-if="selectedTemplate" class="flex flex-wrap gap-2">
        <AppButton size="sm" variant="secondary" @click="run('apply')">{{
          t('Apply to selection')
        }}</AppButton>
        <AppButton
          size="sm"
          variant="secondary"
          :disabled="!selection.length"
          @click="run('replace')"
          >{{ t('Replace saved permissions') }}</AppButton
        >
        <AppButton size="sm" variant="ghost" @click="run('delete')">{{
          t('Delete template')
        }}</AppButton>
      </div>
      <FormInput
        v-model="name"
        label="Template name"
        name="permission-template-name"
        maxlength="80"
      />
      <div class="flex flex-wrap gap-2">
        <AppButton
          size="sm"
          variant="secondary"
          :disabled="!name.trim() || !selection.length"
          @click="run('create')"
          >{{ t('Save selection as new template') }}</AppButton
        >
        <AppButton
          v-if="selectedTemplate"
          size="sm"
          variant="secondary"
          :disabled="!name.trim() || name.trim() === selectedTemplate.name"
          @click="run('rename')"
          >{{ t('Rename template') }}</AppButton
        >
        <AppButton
          v-if="selectedTemplate"
          size="sm"
          variant="secondary"
          :disabled="!name.trim()"
          @click="run('copy')"
          >{{ t('Copy template') }}</AppButton
        >
      </div>
    </fieldset>
    <p v-if="notice" role="status" class="text-sm">{{ t(notice) }}</p>
    <p v-if="removed" role="status" class="text-sm">
      {{ t('Unavailable permissions skipped: {count}', '', { count: removed }) }}
    </p>
    <ul v-if="changed.length" role="status" class="list-inside list-disc text-sm">
      <li v-for="resource in changed" :key="resource.path">
        {{ t(resource.title || resource.path) }} —
        {{
          t(
            resource.policy === 'delegated'
              ? 'Now runs without per-call confirmation. Select it again to allow.'
              : 'Permission changed. Select it again to allow.',
          )
        }}
      </li>
    </ul>
    <p v-if="error" role="alert" class="text-sm text-error">{{ t(error) }}</p>
    <AppButton
      v-if="error && !data"
      size="sm"
      variant="secondary"
      :disabled="busy"
      @click="run('load')"
      >{{ t('Retry') }}</AppButton
    >
  </details>
</template>
