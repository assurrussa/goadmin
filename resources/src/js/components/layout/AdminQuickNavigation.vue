<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { router, usePage } from '@inertiajs/vue3'
import { Search } from 'lucide-vue-next'
import { locale, t } from '@/i18n'
import AppButton from '@/components/ui/AppButton.vue'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { useAdminHeader } from './useAdminHeader'
import { useAdminRecordSearch } from './useAdminRecordSearch'
import { isLocalAdminMenuHref, useAdminNavigation } from './useAdminNavigation'

type MenuItem = { name: string; href?: string; children?: MenuItem[] }
type Destination = { key: string; label: string; context: string; href: string }

const page = usePage()
const { sections } = useAdminNavigation()
const { accountMenuItems } = useAdminHeader()
const open = ref(false)
const query = ref('')
const searchInput = ref<HTMLInputElement>()
const resultList = ref<HTMLUListElement>()
const composing = ref(false)
const activeKey = ref('')
const { enabled, groups: recordGroups, status } = useAdminRecordSearch(open, query, composing)
const showRecordSearch = computed(() => enabled.value && status.value !== 'hidden')
const resultsId = useId()
let shortcutOpener: HTMLElement | undefined
const shortcutLabel = ref('Ctrl+K')

const destinations = computed(() => {
  const entries: Destination[] = []
  const collected = new Set<string>()
  function collect(items: MenuItem[], parents: string[]) {
    for (const item of items) {
      const label = t(item.name)
      if (
        isLocalAdminMenuHref(item.href) &&
        item.href.split(/[?#]/)[0]?.replace(/\/+$/, '') !== '/auth/logout'
      ) {
        const key = JSON.stringify(['section', label, parents, item.href])
        if (!collected.has(key)) {
          collected.add(key)
          entries.push({
            key,
            label,
            context: [...parents, item.href].join(' · '),
            href: item.href,
          })
        }
      }
      if (item.children?.length) collect(item.children, [...parents, label])
    }
  }

  for (const section of sections.value) {
    collect(section.items, section.title ? [t(section.title)] : [])
  }
  collect(
    [
      { name: 'Профиль', href: '/auth/profile' },
      { name: 'Настройки', href: '/auth/profile/settings' },
      ...accountMenuItems.value,
    ],
    [],
  )
  return entries
})

function normalize(value: string): string {
  return value.normalize('NFKC').toLocaleLowerCase(locale.value)
}

const sectionsFound = computed(() => {
  const terms = normalize(query.value).trim().split(/\s+/).filter(Boolean)
  return destinations.value.filter(({ label, context }) => {
    const searchable = normalize(`${label} ${context}`)
    return terms.every((term) => searchable.includes(term))
  })
})
const recordsFound = computed(() =>
  recordGroups.value.flatMap(({ providerKey, title, items }) =>
    items.map((item) => ({
      key: JSON.stringify(['record', providerKey, item.key]),
      label: item.title,
      context: `${title[locale.value] ?? title.text} · ${item.key}`,
      href: item.href,
    })),
  ),
)
const resultGroups = computed(() =>
  [
    { key: 'sections', title: t('Разделы'), items: sectionsFound.value },
    { key: 'records', title: t('Записи'), items: recordsFound.value },
  ].filter((group) => group.items.length),
)
const results = computed(() => resultGroups.value.flatMap((group) => group.items))
const selected = computed(
  () => results.value.find((entry) => entry.key === activeKey.value) ?? results.value[0],
)
const optionId = (key: string) => `${resultsId}-${encodeURIComponent(key)}`
const hint = computed(() =>
  showRecordSearch.value ? t('Название раздела или записи') : t('Название раздела или путь'),
)
const resultMessage = computed(() => {
  if (status.value === 'unavailable') return t('Поиск записей недоступен')
  if (status.value === 'partial') return t('Часть результатов поиска записей недоступна')
  if (status.value === 'loading') return t('Поиск записей…')
  if (enabled.value && status.value === 'idle') return t('Введите название записи')
  if (status.value === 'ready' && !recordsFound.value.length) return t('Записи не найдены')
  if (!results.value.length) return t('Совпадений нет')
  return ''
})
watch(
  query,
  () => {
    activeKey.value = ''
    if (resultList.value) resultList.value.scrollTop = 0
  },
  { flush: 'sync' },
)
watch(
  open,
  (value) => {
    if (!value) {
      composing.value = false
      query.value = ''
      activeKey.value = ''
    }
  },
  { flush: 'sync' },
)
watch(
  () => page.url,
  () => {
    open.value = false
  },
  { flush: 'sync' },
)

function visit(destination: Destination) {
  router.get(destination.href, {}, { onStart: () => (open.value = false) })
}

function onSearchKeydown(event: KeyboardEvent) {
  if (event.isComposing || composing.value || !selected.value) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    const count = results.value.length
    const index = results.value.indexOf(selected.value)
    const change = event.key === 'ArrowDown' ? 1 : -1
    const entry = results.value[(index + change + count) % count]!
    activeKey.value = entry.key
    document.getElementById(optionId(entry.key))?.scrollIntoView?.({ block: 'nearest' })
  } else if (event.key === 'Enter' && !event.repeat) {
    event.preventDefault()
    visit(selected.value)
  }
}

const editorSelector =
  'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="combobox"]'

function openWithShortcut(event: KeyboardEvent) {
  if (
    open.value ||
    event.defaultPrevented ||
    event.repeat ||
    event.isComposing ||
    event.altKey ||
    event.shiftKey ||
    !(event.ctrlKey || event.metaKey) ||
    (event.code !== 'KeyK' && !['k', 'л'].includes(event.key.toLowerCase()))
  )
    return

  const active = document.activeElement
  if (
    active?.closest(editorSelector) ||
    event.composedPath().some((node) => node instanceof Element && node.matches(editorSelector))
  )
    return
  const dialogs = document.querySelectorAll('dialog[open], [role="dialog"], [role="alertdialog"]')
  if (
    Array.from(dialogs).some(
      (dialog) => !dialog.closest('[hidden], [inert], [aria-hidden="true"], [data-state="closed"]'),
    )
  )
    return

  event.preventDefault()
  shortcutOpener = active instanceof HTMLElement && active !== document.body ? active : undefined
  open.value = true
}

function focusSearch(event: Event) {
  event.preventDefault()
  searchInput.value?.focus()
}

function restoreShortcutFocus(event: Event) {
  const opener = shortcutOpener
  shortcutOpener = undefined
  if (opener?.isConnected) {
    opener.focus()
    if (document.activeElement === opener) event.preventDefault()
  }
}

onMounted(() => {
  if (/Macintosh|iPhone|iPad|iPod/.test(navigator.userAgent)) shortcutLabel.value = '⌘K'
  document.addEventListener('keydown', openWithShortcut)
})
onUnmounted(() => document.removeEventListener('keydown', openWithShortcut))
</script>

<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child>
      <AppButton
        data-quick-navigation-trigger
        variant="ghost"
        size="icon-sm"
        class="shrink-0 lg:w-auto lg:px-2"
        :aria-label="enabled ? t('Поиск по админке') : t('Перейти к разделу')"
        aria-keyshortcuts="Control+K Meta+K"
      >
        <Search class="size-4" aria-hidden="true" />
        <span class="hidden lg:inline">{{
          enabled ? t('Поиск по админке') : t('Перейти к разделу')
        }}</span>
        <kbd
          aria-hidden="true"
          class="hidden rounded border border-border-primary px-1 text-xs text-text-secondary lg:inline"
          >{{ shortcutLabel }}</kbd
        >
      </AppButton>
    </DialogTrigger>

    <DialogContent
      data-quick-navigation
      aria-modal="true"
      class="max-h-[calc(100dvh-2rem)] overflow-y-auto"
      @open-auto-focus="focusSearch"
      @close-auto-focus="restoreShortcutFocus"
    >
      <DialogTitle class="pr-6">{{ t('Быстрый переход') }}</DialogTitle>
      <DialogDescription class="sr-only">{{ hint }}</DialogDescription>
      <input
        ref="searchInput"
        v-model="query"
        type="text"
        role="combobox"
        aria-autocomplete="list"
        :aria-label="showRecordSearch ? t('Поиск по админке') : t('Поиск разделов')"
        :aria-controls="resultsId"
        :aria-expanded="results.length > 0"
        :aria-activedescendant="selected ? optionId(selected.key) : undefined"
        :placeholder="hint"
        autocomplete="off"
        class="h-10 w-full rounded-md border border-border-primary bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        @compositionstart="composing = true"
        @compositionend="composing = false"
        @keydown="onSearchKeydown"
      />
      <ul
        v-show="results.length"
        ref="resultList"
        :id="resultsId"
        :aria-label="t('Результаты поиска')"
        role="listbox"
        class="max-h-[50dvh] space-y-1 overflow-y-auto"
      >
        <li v-for="group in resultGroups" :key="group.key" role="group" :aria-label="group.title">
          <p v-if="showRecordSearch" class="px-3 py-1 text-xs font-semibold text-text-secondary">
            {{ group.title }}
          </p>
          <ul role="presentation">
            <li
              v-for="entry in group.items"
              :id="optionId(entry.key)"
              :key="entry.key"
              role="option"
              :aria-selected="entry.key === selected?.key"
              class="cursor-pointer rounded-md px-3 py-2 text-sm hover:bg-surface-variant"
              :class="entry.key === selected?.key && 'goadmin-selection-fill bg-primary/10'"
              @click="visit(entry)"
            >
              <span class="block truncate font-medium">{{ entry.label }}</span>
              <span class="block truncate text-xs text-text-secondary">{{ entry.context }}</span>
            </li>
          </ul>
        </li>
      </ul>
      <p v-if="resultMessage" aria-hidden="true" class="text-sm text-text-secondary">
        {{ resultMessage }}
      </p>
      <p class="sr-only" role="status">
        {{
          recordsFound.length
            ? t('Найдено записей — {count}', undefined, { count: recordsFound.length })
            : ''
        }}
        {{ resultMessage }}
      </p>
    </DialogContent>
  </Dialog>
</template>
