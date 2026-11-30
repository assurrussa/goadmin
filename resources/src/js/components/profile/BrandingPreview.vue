<script setup lang="ts">
import { ref, watchPostEffect, nextTick } from 'vue'
import { type ThemeMode } from '@/appearance/canvas'
import { contrastOnSurface } from '@/appearance/brand'
import { t } from '@/i18n'
import AppButton from '@/components/ui/AppButton.vue'
import AppBadge from '@/components/ui/AppBadge.vue'
import { Card, CardContent } from '@/components/ui/card'
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
  DialogClose,
} from '@/components/ui/dialog'

const props = defineProps<{
  mode: ThemeMode
  palette: Record<string, string>
  name: string
  logo: string
}>()
const card = ref<HTMLElement>()
const link = ref<HTMLAnchorElement>()
const lowContrast = ref(false)
watchPostEffect(async (onCleanup) => {
  // The DOM must already have the draft tokens, including project overrides.
  void props.palette
  const surface = card.value
  const anchor = link.value
  if (!surface || !anchor) return
  let current = true
  onCleanup(() => {
    current = false
  })
  await nextTick()
  if (!current) return
  const ratio = contrastOnSurface(anchor, surface)
  lowContrast.value = ratio !== undefined && ratio < 4.5
})
</script>
<template>
  <div
    :class="{ dark: mode === 'dark' }"
    :style="palette"
    class="goadmin-canvas min-w-0 self-start space-y-4 rounded-xl border border-border-primary p-4 text-text-primary"
  >
    <header
      class="flex flex-wrap items-center justify-between gap-2 border-b border-border-primary pb-3"
    >
      <div class="flex min-w-0 items-center gap-2">
        <img v-if="logo" :src="logo" alt="" class="h-9 w-9 shrink-0 object-contain" />
        <strong class="min-w-0 [overflow-wrap:anywhere]">{{ name || t('Админка') }}</strong>
      </div>
      <span class="text-xs text-text-secondary">{{
        t(mode === 'dark' ? 'Тёмная' : 'Светлая')
      }}</span>
    </header>
    <div aria-hidden="true" class="flex flex-wrap gap-3 text-xs text-text-secondary">
      <span>{{ t('Главная') }}</span
      ><span class="border-b-2 border-current text-text-primary">{{ t('Товары') }}</span>
    </div>
    <div ref="card" class="rounded-xl bg-card">
      <Card
        ><CardContent class="space-y-4 pt-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-lg font-semibold">{{ t('Список товаров') }}</h4>
            <Dialog>
              <DialogTrigger as-child
                ><AppButton size="sm">{{ t('Открыть карточку') }}</AppButton></DialogTrigger
              >
              <DialogContent :class="{ dark: mode === 'dark' }" :style="palette">
                <DialogHeader>
                  <DialogTitle>{{ t('Карточка товара') }}</DialogTitle>
                  <DialogDescription
                    >{{ t('Предпросмотр') }} · {{ t('Настольная лампа') }}</DialogDescription
                  >
                </DialogHeader>
                <p>
                  <AppBadge variant="success">{{ t('Активен') }}</AppBadge>
                </p>
                <DialogFooter
                  ><DialogClose as-child
                    ><AppButton variant="secondary">{{ t('Закрыть') }}</AppButton></DialogClose
                  ></DialogFooter
                >
              </DialogContent>
            </Dialog>
          </div>
          <label class="flex flex-col gap-2 text-sm"
            >{{ t('Поиск') }}
            <input
              :value="t('Лампа')"
              readonly
              class="appearance-select rounded-lg border border-current/30 bg-transparent px-3 text-inherit"
            />
          </label>
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-border-primary text-text-secondary">
                <th scope="col" class="px-2 py-2">{{ t('Название') }}</th>
                <th scope="col" class="px-2 py-2">{{ t('Статус') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr class="goadmin-data-row goadmin-selected-row">
                <td class="px-2 py-2">{{ t('Настольная лампа') }}</td>
                <td class="px-2 py-2">
                  <AppBadge variant="success">{{ t('Активен') }}</AppBadge>
                </td>
              </tr>
              <tr class="goadmin-data-row">
                <td class="px-2 py-2">{{ t('Подвесная лампа') }}</td>
                <td class="px-2 py-2">
                  <AppBadge variant="warning">{{ t('Черновик') }}</AppBadge>
                </td>
              </tr>
            </tbody>
          </table>
          <a
            ref="link"
            href="#branding"
            class="goadmin-link inline-flex min-h-11 items-center text-sm underline underline-offset-2"
            @click.prevent
            >{{ t('Пример ссылки') }}</a
          >
        </CardContent></Card
      >
    </div>
    <p v-if="lowContrast" role="status" class="text-sm text-text-primary">
      {{ t('Цвет ссылки сливается с поверхностью карточки. Можно выбрать другой оттенок.') }}
    </p>
  </div>
</template>
