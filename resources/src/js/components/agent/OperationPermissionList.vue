<script setup lang="ts">
import { computed, useId } from 'vue'
import { Layers3 } from 'lucide-vue-next'
import { Checkbox } from '@/components/ui/checkbox'
import { t } from '@/i18n'
import {
  operationAppearance,
  operationGroupLabel,
  operationPolicy,
  type OperationPolicy,
} from './operationPresentation'

interface OperationPermission {
  path: string
  title?: string
  description?: string
  group?: string
  scope?: string
  operationId?: string
  confirmed?: boolean
  policy?: OperationPolicy
  tools?: { name: string; description?: string; fields?: string[] }[]
}

const props = defineProps<{
  operations: OperationPermission[]
  selected: string[]
  disabled?: boolean
  groupSelection?: boolean
  confirmationHelp?: string
}>()
const emit = defineEmits<{ select: [path: string, checked: boolean] }>()
const prefix = useId()

const policyOrder = { read: 0, confirmed: 1, delegated: 2 } as const
const policyGroup = {
  read: 'Read',
  confirmed: 'Actions with confirmation',
  delegated: 'Changes without per-action confirmation',
} as const

const groups = computed(() => {
  const byGroup = new Map<string, OperationPermission[]>()
  for (const operation of props.operations) {
    const label =
      operationGroupLabel(operation.group, operation.operationId) ??
      policyGroup[operationPolicy(operation)]
    const group = byGroup.get(label) ?? []
    group.push(operation)
    byGroup.set(label, group)
  }
  return Array.from(byGroup, ([label, operations]) => ({
    label,
    operations: operations.toSorted(
      (a, b) => policyOrder[operationPolicy(a)] - policyOrder[operationPolicy(b)],
    ),
  }))
})

function operationID(path: string) {
  return `${prefix}-operation-${encodeURIComponent(path)}`
}

function describedBy(operation: OperationPermission) {
  const id = operationID(operation.path)
  return [
    `${id}-policy`,
    operation.description && `${id}-description`,
    operationPolicy(operation) === 'confirmed' && `${id}-confirmation`,
    operation.scope && `${id}-scope`,
  ]
    .filter(Boolean)
    .join(' ')
}

function selectGroup(operations: OperationPermission[], checked: boolean) {
  for (const operation of operations) emit('select', operation.path, checked)
}
</script>

<template>
  <div data-agent-permission-list class="space-y-4">
    <fieldset
      v-for="group in groups"
      :key="group.label"
      :disabled="disabled"
      class="min-w-0 overflow-hidden rounded-xl border border-border-primary bg-card"
    >
      <legend class="sr-only">{{ t(group.label) }}</legend>
      <div
        class="flex flex-wrap items-center justify-between gap-2 border-b border-border-primary bg-secondary/55 px-4 py-2.5 sm:px-5"
      >
        <span
          aria-hidden="true"
          class="flex min-w-0 items-center gap-2 text-sm font-semibold text-text-primary"
        >
          <Layers3 class="size-4 shrink-0 text-text-secondary" />
          <span class="[overflow-wrap:anywhere]">{{ t(group.label) }}</span>
        </span>
        <div v-if="groupSelection && group.operations.length > 1" class="flex items-center gap-2">
          <Checkbox
            :id="`${prefix}-group-${encodeURIComponent(group.label)}`"
            :disabled="disabled"
            :model-value="group.operations.every((operation) => selected.includes(operation.path))"
            @update:model-value="selectGroup(group.operations, $event === true)"
          />
          <label
            :for="`${prefix}-group-${encodeURIComponent(group.label)}`"
            class="cursor-pointer text-xs font-medium text-text-secondary"
          >
            {{ t('Select all in this group') }}
          </label>
        </div>
      </div>

      <div class="divide-y divide-border-primary">
        <div
          v-for="operation in group.operations"
          :key="operation.path"
          :data-operation-path="operation.path"
          class="grid min-w-0 grid-cols-[1.5rem_minmax(0,1fr)] items-start gap-x-3 px-4 py-3.5 transition-colors sm:px-5"
          :class="selected.includes(operation.path) ? 'bg-primary/[0.07]' : 'hover:bg-secondary/25'"
        >
          <Checkbox
            :id="operationID(operation.path)"
            :aria-describedby="describedBy(operation)"
            :model-value="selected.includes(operation.path)"
            :disabled="disabled"
            class="mt-0.5 size-6"
            @update:model-value="emit('select', operation.path, $event === true)"
          />
          <div class="min-w-0 space-y-1.5">
            <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5">
              <label
                :for="operationID(operation.path)"
                class="min-w-0 cursor-pointer text-sm font-semibold leading-snug text-text-primary [overflow-wrap:anywhere]"
              >
                {{ t(operation.title || operation.path) }}
              </label>
              <span
                :id="`${operationID(operation.path)}-policy`"
                class="inline-flex max-w-full items-center gap-1.5 rounded-md px-2 py-1 text-xs font-semibold leading-snug"
                :class="operationAppearance[operationPolicy(operation)].tone"
              >
                <component
                  :is="operationAppearance[operationPolicy(operation)].icon"
                  class="size-3.5 shrink-0"
                  aria-hidden="true"
                />
                {{ t(operationAppearance[operationPolicy(operation)].label) }}
              </span>
            </div>
            <p
              v-if="operation.description"
              :id="`${operationID(operation.path)}-description`"
              class="text-sm leading-relaxed text-text-secondary [overflow-wrap:anywhere]"
            >
              {{ t(operation.description) }}
            </p>
            <p
              v-if="operationPolicy(operation) === 'confirmed'"
              :id="`${operationID(operation.path)}-confirmation`"
              class="text-xs font-medium leading-relaxed text-warning"
            >
              {{
                t(confirmationHelp ?? 'Each proposal requires your confirmation in this browser.')
              }}
            </p>
            <p
              v-if="operation.scope"
              :id="`${operationID(operation.path)}-scope`"
              class="text-xs leading-relaxed text-text-secondary [overflow-wrap:anywhere]"
            >
              <span class="font-semibold text-text-primary">{{ t('Access limits') }}</span>
              <span aria-hidden="true"> · </span>{{ t(operation.scope) }}
            </p>
            <details v-if="operation.tools?.length" class="text-sm">
              <summary class="cursor-pointer text-text-secondary">
                {{ t('Tools and data') }}
              </summary>
              <ul class="mt-2 space-y-2 text-text-secondary">
                <li
                  v-for="tool in operation.tools"
                  :key="tool.name"
                  class="[overflow-wrap:anywhere]"
                >
                  <code>{{ tool.name }}</code>
                  <p v-if="tool.description">{{ t(tool.description) }}</p>
                  <p v-if="tool.fields?.length">{{ tool.fields.join(', ') }}</p>
                </li>
              </ul>
            </details>
          </div>
        </div>
      </div>
    </fieldset>
  </div>
</template>
