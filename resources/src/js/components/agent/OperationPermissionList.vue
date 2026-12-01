<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { CircleHelp } from 'lucide-vue-next'
import AppButton from '@/components/ui/AppButton.vue'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { TooltipProvider } from '@/components/ui/tooltip'
import { t } from '@/i18n'
import OperationRow from './OperationRow.vue'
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
    entries: operations
      .toSorted((a, b) => policyOrder[operationPolicy(a)] - policyOrder[operationPolicy(b)])
      .map((operation) => ({
        operation,
        appearance: operationAppearance[operationPolicy(operation)],
      })),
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

const permissionList = ref<HTMLElement>()
const detailsBody = ref<HTMLElement>()
const detailsPath = ref('')
const detailsOpen = ref(false)
const details = computed(() =>
  props.operations.find((operation) => operation.path === detailsPath.value),
)
let detailsTrigger: HTMLElement | null = null

watch(details, (operation) => {
  if (!operation) detailsOpen.value = false
})

function detailsLabel(operation: OperationPermission) {
  return t('Details for {resource}', '', { resource: t(operation.title || operation.path) })
}

function showDetails(path: string, event: MouseEvent) {
  detailsTrigger = event.currentTarget as HTMLElement
  detailsPath.value = path
  detailsOpen.value = true
}

function focusDetailsBody(event: Event) {
  event.preventDefault()
  detailsBody.value?.focus()
}

function restoreDetailsFocus(event: Event) {
  event.preventDefault()
  const focusTarget = detailsTrigger?.isConnected ? detailsTrigger : permissionList.value
  detailsTrigger = null
  focusTarget?.focus()
}

const confirmation = computed(() =>
  t(props.confirmationHelp ?? 'Each proposal requires your confirmation in this browser.'),
)

function selectGroup(entries: { operation: OperationPermission }[], checked: boolean) {
  for (const { operation } of entries) emit('select', operation.path, checked)
}
</script>

<template>
  <TooltipProvider :delay-duration="150">
    <div ref="permissionList" data-agent-permission-list tabindex="-1" class="space-y-4">
      <fieldset
        v-for="group in groups"
        :key="group.label"
        :disabled="disabled"
        class="min-w-0 overflow-hidden rounded-xl border border-border-primary bg-card"
      >
        <legend class="sr-only">{{ t(group.label) }}</legend>
        <div
          class="flex flex-wrap items-center justify-between gap-2 border-b border-border-primary bg-secondary/50 px-4 py-2.5 sm:px-5"
        >
          <span
            aria-hidden="true"
            class="min-w-0 text-sm font-semibold text-text-primary [overflow-wrap:anywhere]"
          >
            {{ t(group.label) }}
          </span>
          <div v-if="groupSelection && group.entries.length > 1" class="flex items-center gap-2">
            <Checkbox
              :id="`${prefix}-group-${encodeURIComponent(group.label)}`"
              :disabled="disabled"
              :model-value="
                group.entries.every(({ operation }) => selected.includes(operation.path))
              "
              @update:model-value="selectGroup(group.entries, $event === true)"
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
          <OperationRow
            v-for="{ operation, appearance } in group.entries"
            :key="operation.path"
            :data-operation-path="operation.path"
            :icon="appearance.icon"
            :icon-tone="appearance.tone"
            :policy-label="t(appearance.label)"
            :description="operation.description ? t(operation.description) : undefined"
            :description-id="`${operationID(operation.path)}-description`"
            class="px-4 py-3.5 transition-colors sm:px-5"
            :class="
              selected.includes(operation.path) ? 'bg-primary/[0.07]' : 'hover:bg-secondary/25'
            "
          >
            <template #selection>
              <Checkbox
                :id="operationID(operation.path)"
                :aria-describedby="describedBy(operation)"
                :model-value="selected.includes(operation.path)"
                :disabled="disabled"
                class="size-6"
                @update:model-value="emit('select', operation.path, $event === true)"
              />
            </template>
            <template #title>
              <label
                :for="operationID(operation.path)"
                class="block cursor-pointer text-sm font-semibold leading-snug text-text-primary [overflow-wrap:anywhere]"
              >
                {{ t(operation.title || operation.path) }}
              </label>
            </template>
            <span :id="`${operationID(operation.path)}-policy`" class="sr-only">
              {{ t(appearance.label) }}
            </span>
            <span
              v-if="operationPolicy(operation) === 'confirmed'"
              :id="`${operationID(operation.path)}-confirmation`"
              class="sr-only"
            >
              {{ confirmation }}
            </span>
            <span
              v-if="operation.scope"
              :id="`${operationID(operation.path)}-scope`"
              class="sr-only"
            >
              {{ t('Access limits') }}. {{ t(operation.scope) }}
            </span>
            <template #actions>
              <AppButton
                size="sm"
                variant="outline"
                class="size-9 px-0 md:w-[6.75rem] md:px-2"
                aria-haspopup="dialog"
                :aria-label="detailsLabel(operation)"
                :title="detailsLabel(operation)"
                @click="showDetails(operation.path, $event)"
              >
                <CircleHelp class="size-4" aria-hidden="true" />
                <span class="hidden md:inline">{{ t('Details') }}</span>
              </AppButton>
            </template>
          </OperationRow>
        </div>
      </fieldset>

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
                {{ t(details.title || details.path) }}
              </DialogTitle>
            </DialogHeader>
            <DialogDescription class="[overflow-wrap:anywhere]">
              {{ t(details.description || operationAppearance[operationPolicy(details)].label) }}
            </DialogDescription>
            <div class="space-y-2 rounded-lg border border-border-primary p-3 text-sm">
              <p
                class="flex items-start gap-2 rounded-md px-2 py-1.5 font-semibold"
                :class="operationAppearance[operationPolicy(details)].tone"
              >
                <component
                  :is="operationAppearance[operationPolicy(details)].icon"
                  class="mt-0.5 size-4 shrink-0"
                  aria-hidden="true"
                />
                {{ t(operationAppearance[operationPolicy(details)].label) }}
              </p>
              <p v-if="operationPolicy(details) === 'confirmed'" class="text-text-secondary">
                {{ confirmation }}
              </p>
              <div v-if="details.scope" class="space-y-1">
                <h3 class="font-semibold">{{ t('Access limits') }}</h3>
                <p class="text-text-secondary [overflow-wrap:anywhere]">{{ t(details.scope) }}</p>
              </div>
            </div>
            <section v-if="details.tools?.length" class="space-y-2">
              <h3 class="text-sm font-semibold">{{ t('Tools and data') }}</h3>
              <ul class="divide-y divide-border-primary rounded-lg border border-border-primary">
                <li
                  v-for="tool in details.tools"
                  :key="tool.name"
                  class="space-y-1 p-3 text-sm [overflow-wrap:anywhere]"
                >
                  <code class="font-medium">{{ tool.name }}</code>
                  <p v-if="tool.description" class="text-text-secondary">
                    {{ t(tool.description) }}
                  </p>
                  <p v-if="tool.fields?.length" class="text-xs text-text-secondary">
                    {{ tool.fields.join(', ') }}
                  </p>
                </li>
              </ul>
            </section>
          </section>
        </DialogContent>
      </Dialog>
    </div>
  </TooltipProvider>
</template>
