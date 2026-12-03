<template>
  <div
    data-ui="datagrid"
    data-part="table"
    class="rounded-[var(--goadmin-card-radius,var(--radius-xl,0.75rem))] overflow-hidden bg-card"
  >
    <div class="relative w-full overflow-auto">
      <Table>
        <TableHeader
          class="bg-[var(--goadmin-table-header-bg,var(--goadmin-palette-table-bg,var(--color-surface)))]"
        >
          <TableRow class="hover:bg-transparent border-border-primary">
            <TableHead
              v-if="config.behaviour?.selectable"
              class="w-12 px-6 sm:w-16 sm:px-8 sticky left-0 bg-[var(--goadmin-table-header-bg,var(--goadmin-palette-table-bg,var(--color-surface)))] z-20"
            >
              <Checkbox
                :model-value="allSelected"
                :disabled="selectionDisabled"
                :aria-label="t('Выбрать все строки')"
                class="absolute left-4 top-1/2 -mt-2 sm:left-6"
                @update:model-value="$emit('toggle-select-all')"
              />
            </TableHead>
            <TableHead
              v-for="column in config.columns"
              :key="column.key"
              scope="col"
              class="group text-left text-xs font-medium text-text-tertiary uppercase tracking-wider whitespace-nowrap h-auto"
              :class="column.sortable ? 'p-0' : 'px-6 py-3'"
              :aria-sort="
                column.sortable && sortBy === column.key
                  ? sortOrder === 'asc'
                    ? 'ascending'
                    : 'descending'
                  : undefined
              "
            >
              <button
                data-ui="datagrid"
                data-part="sort"
                v-if="column.sortable"
                type="button"
                class="flex w-full items-center space-x-1 px-6 py-3 text-left uppercase tracking-wider hover:bg-surface-variant transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                @click="$emit('sort', column.key)"
              >
                <span>{{ t(column.label) }}</span>
                <span
                  aria-hidden="true"
                  class="flex-none rounded text-text-tertiary group-hover:visible"
                  :class="sortBy === column.key ? 'text-primary' : ''"
                >
                  <ArrowUp v-if="sortBy === column.key && sortOrder === 'asc'" class="h-4 w-4" />
                  <ArrowDown
                    v-else-if="sortBy === column.key && sortOrder === 'desc'"
                    class="h-4 w-4"
                  />
                  <ArrowUpDown v-else class="h-4 w-4 opacity-60" />
                </span>
              </button>
              <span v-else>{{ t(column.label) }}</span>
            </TableHead>
            <!-- Sticky Actions Column Header -->
            <TableHead
              v-if="hasAnyActions"
              class="relative px-6 py-3 sticky right-0 bg-[var(--goadmin-table-header-bg,var(--goadmin-palette-table-bg,var(--color-surface)))] z-20 whitespace-nowrap h-auto"
            >
              <span class="sr-only">{{ t('Действия') }}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="bg-card">
          <TableRow
            v-for="item in items"
            :key="getItemId(item, config)"
            :class="{ 'goadmin-selected-row': selectedItems.includes(getItemId(item, config)) }"
            class="goadmin-data-row transition-colors duration-200 border-border-primary"
          >
            <TableCell
              v-if="config.behaviour?.selectable"
              class="relative w-12 px-6 sm:w-16 sm:px-8 sticky left-0 bg-card z-10"
            >
              <Checkbox
                :disabled="
                  selectionDisabled ||
                  (config.workflow &&
                    (!item.selectionId ||
                      (selectedItems.length >= 100 &&
                        !selectedItems.includes(getItemId(item, config)))))
                "
                :model-value="selectedItems.includes(getItemId(item, config))"
                :aria-label="t('Выбрать строку {id}', undefined, { id: getItemId(item, config) })"
                class="absolute left-4 top-1/2 -mt-2 sm:left-6"
                @update:model-value="$emit('toggle-select-item', getItemId(item, config))"
              />
            </TableCell>
            <TableCell
              v-for="column in config.columns"
              :key="column.key"
              class="px-6 py-4 whitespace-nowrap text-sm text-text-primary"
            >
              <!-- Badge for select type -->
              <AppStatus
                v-if="
                  (column.type === 'select' || column.type === 'badge') &&
                  column.badges &&
                  getColumnValue(item, column.key) != null
                "
                :variant="getBadgeVariant(getColumnValue(item, column.key), column.badges)"
                class="inline-flex"
              >
                {{ formatValue(getColumnValue(item, column.key), column) }}
              </AppStatus>
              <!-- Boolean values -->
              <span
                v-else-if="
                  column.type === 'boolean' && (getColumnValue(item, column.key) ?? '') === ''
                "
                class="text-text-tertiary"
                >—</span
              >
              <span
                v-else-if="column.type === 'boolean'"
                :class="getColumnValue(item, column.key) ? 'text-success' : 'text-error'"
                class="inline-flex items-center"
              >
                <CheckCircle2 v-if="getColumnValue(item, column.key)" class="h-4 w-4 mr-1" />
                <XCircle v-else class="h-4 w-4 mr-1" />
                {{ getColumnValue(item, column.key) ? t('Да') : t('Нет') }}
              </span>
              <!-- Rich Text values -->
              <div
                v-else-if="column.type === 'richtext'"
                class="richtext-preview max-w-xs overflow-hidden"
              >
                <div
                  v-if="isRichTextJSON(getColumnValue(item, column.key))"
                  class="prose prose-sm max-w-none text-ellipsis"
                  v-html="renderRichTextPreview(getColumnValue(item, column.key))"
                ></div>
                <span v-else class="text-text-tertiary italic">
                  {{ formatValue(getColumnValue(item, column.key), column) }}
                </span>
              </div>
              <!-- Standard value -->
              <span v-else class="font-medium">
                {{ formatValue(getColumnValue(item, column.key), column) }}
              </span>
            </TableCell>
            <!-- Sticky Actions Column Cell -->
            <TableCell
              v-if="hasAnyActions"
              class="px-6 py-4 whitespace-nowrap text-right text-sm font-medium sticky right-0 bg-card z-10"
            >
              <div v-if="item.actions?.length" class="flex items-center justify-end gap-1">
                <template v-for="{ action, href } in inlineActions(item)" :key="action.key">
                  <AppButton
                    v-if="href"
                    as-child
                    variant="ghost"
                    size="icon-sm"
                    class="h-8 w-8 p-0"
                    :class="getActionClass(action)"
                  >
                    <Link :href="href" :title="t(action.label)" :aria-label="t(action.label)">
                      <Pencil v-if="action.key === 'edit'" class="h-4 w-4" />
                      <Eye v-else class="h-4 w-4" />
                    </Link>
                  </AppButton>
                  <AppButton
                    v-else
                    variant="ghost"
                    size="icon-sm"
                    class="h-8 w-8 p-0"
                    :class="getActionClass(action)"
                    @click="$emit('action', action.key, item.item)"
                    :title="t(action.label)"
                    :aria-label="t(action.label)"
                  >
                    <Pencil v-if="action.key === 'edit'" class="h-4 w-4" />
                    <Eye v-else-if="['show', 'view'].includes(action.key)" class="h-4 w-4" />
                    <Trash2 v-else-if="action.key === 'delete'" class="h-4 w-4 text-destructive" />
                    <component :is="action.icon" v-else-if="action.icon" class="h-4 w-4" />
                    <span v-else class="sr-only">{{ t(action.label) }}</span>
                  </AppButton>
                </template>

                <DropdownMenu
                  v-if="
                    item.actions.filter((a) => !['edit', 'show', 'view', 'delete'].includes(a.key))
                      .length > 0
                  "
                >
                  <DropdownMenuTrigger as-child>
                    <AppButton variant="ghost" size="icon-sm" class="h-8 w-8 p-0">
                      <span class="sr-only">{{ t('Еще') }}</span>
                      <MoreHorizontal class="h-4 w-4" />
                    </AppButton>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuLabel>{{ t('Действия') }}</DropdownMenuLabel>
                    <template v-for="action in item.actions" :key="action.key">
                      <DropdownMenuItem
                        v-if="!['edit', 'show', 'view', 'delete'].includes(action.key)"
                        @click="$emit('action', action.key, item.item)"
                        :class="
                          action.variant === 'danger'
                            ? 'text-destructive focus:text-destructive'
                            : ''
                        "
                      >
                        {{ t(action.label) }}
                      </DropdownMenuItem>
                    </template>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { t, locale } from '@/i18n'
import { recordFieldValue } from '@/lib/recordFieldValue'
import { Link } from '@inertiajs/vue3'

import { dataGridOption, dataGridRowId } from '~/composables/useDataGrid.ts'
import type { Config, Column, DataItem, DataItemValue } from '~/composables/useDataGrid.ts'
import { computed } from 'vue'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  CheckCircle2,
  Eye,
  MoreHorizontal,
  Pencil,
  Trash2,
  XCircle,
} from 'lucide-vue-next'
import AppStatus from '@/components/ui/AppStatus.vue'
import AppButton from '@/components/ui/AppButton.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { isRichTextJSON, renderRichTextPreview } from './richTextPreview'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

// Props interface
interface Props {
  config: Config
  items: DataItem[]
  sortBy: string
  sortOrder: 'asc' | 'desc'
  selectedItems: (string | number)[]
  allSelected: boolean
  selectionDisabled?: boolean
  formatCell?: (key: string, value: unknown) => string | undefined
  rowActionHref?: (key: string, item: DataItemValue) => string | undefined
}

// Define props with defaults
const props = withDefaults(defineProps<Props>(), {
  config: () => ({}),
  items: () => [],
  sortBy: '',
  sortOrder: 'desc',
  selectedItems: () => [],
  allSelected: false,
  selectionDisabled: false,
})

// Define emits
defineEmits<{
  sort: [columnKey: string]
  'toggle-select-all': []
  'toggle-select-item': [id: string | number]
  action: [actionKey: string, item: DataItemValue]
  'inline-create': []
}>()

// Computed properties
const hasAnyActions = computed((): boolean => {
  return Object.values(props.items).some((item) => item.actions && item.actions.length > 0)
})

const inlineActions = (row: DataItem) =>
  row.actions.flatMap((action) => {
    if (action.key === 'delete') return [{ action, href: undefined }]
    if (!['edit', 'show', 'view'].includes(action.key)) return []
    return [{ action, href: props.rowActionHref?.(action.key, row.item) }]
  })

const getActionClass = (action: { key: string; variant?: string }) => {
  if (action.variant === 'danger' || action.key === 'delete') {
    return 'text-destructive hover:text-destructive'
  }
  if (action.key === 'show' || action.key === 'view') {
    return 'text-primary hover:text-primary-dark'
  }
  return 'text-text-secondary hover:text-text-primary'
}

// Helper function to safely get item ID
const getItemId = (item: DataItem, config: Config): string | number => {
  const id = dataGridRowId(item, config)
  return typeof id === 'string' || typeof id === 'number' ? id : String(id)
}

const getColumnValue = (item: DataItem, columnKey: string) =>
  recordFieldValue(item.item, columnKey, item.values)

const formatValue = (value: unknown, column: Column): string => {
  if (value == null) return ''
  const hasOptions = column.type === 'select' || column.type === 'badge'
  const badgeLabel = hasOptions && column.badges?.[String(value)]?.label
  if (badgeLabel) return t(badgeLabel)
  const formatted = value === '' ? undefined : props.formatCell?.(column.key, value)
  if (formatted !== undefined) return formatted

  if (hasOptions && (typeof value === 'string' || typeof value === 'number')) {
    const option = dataGridOption(column, value)
    if (option?.label) return t(option.label)
  }

  if (column.type === 'date' && column.format) {
    // Go's sql.NullTime is serialized as { Time, Valid }. Keep this shape
    // intact until formatting so absent confirmations do not become invalid dates.
    if (typeof value === 'object' && 'Valid' in value && 'Time' in value) {
      if (value.Valid !== true) return ''
      value = value.Time
    }
    if (typeof value !== 'string' && typeof value !== 'number') return ''
    if (value === '') return ''
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return ''
    return date.toLocaleDateString(locale.value === 'en' ? 'en-GB' : 'ru-RU', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
  }

  return String(value)
}

const getBadgeVariant = (
  value: unknown,
  badges: Record<string | number, { label: string; variant: string }>,
): 'primary' | 'secondary' | 'success' | 'warning' | 'danger' | 'info' | 'outline' => {
  const safeValue = typeof value === 'string' || typeof value === 'number' ? value : String(value)
  const badge = badges[safeValue]
  if (!badge) return 'secondary'

  const variants: Record<
    string,
    'primary' | 'secondary' | 'success' | 'warning' | 'danger' | 'info' | 'outline'
  > = {
    success: 'success',
    danger: 'danger',
    warning: 'warning',
    info: 'info',
    primary: 'primary',
    secondary: 'secondary',
    outline: 'outline',
  }

  return variants[badge.variant] || 'secondary'
}
</script>
