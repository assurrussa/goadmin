<script setup lang="ts">
import { ref, watchPostEffect, nextTick } from 'vue'
import { type ThemeMode } from '@/appearance/canvas'
import { contrastOnSurface } from '@/appearance/brand'
import { t } from '@/i18n'
import { House, Package } from 'lucide-vue-next'
import AdminBrand from '@/components/layout/AdminBrand.vue'
import FormInput from '@/components/form/FormInput.vue'
import AppButton from '@/components/ui/AppButton.vue'
import AppStatus from '@/components/ui/AppStatus.vue'
import { Card, CardContent } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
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
      <AdminBrand :preview="{ name, logo }" />
      <span class="text-xs text-text-secondary">{{
        t(mode === 'dark' ? 'Тёмная' : 'Светлая')
      }}</span>
    </header>
    <div class="flex flex-wrap items-start gap-3">
      <aside aria-hidden="true" class="flex w-full flex-wrap gap-1 text-xs min-[1280px]:w-24">
        <span class="inline-flex items-center gap-2 rounded-md px-2 py-2 text-text-secondary">
          <House class="size-4 shrink-0" />{{ t('Главная') }}
        </span>
        <span class="goadmin-selection-fill inline-flex items-center gap-2 rounded-md px-2 py-2">
          <Package class="size-4 shrink-0" />{{ t('Товары') }}
        </span>
      </aside>
      <div ref="card" class="min-w-0 flex-[1_1_16rem] rounded-xl bg-card">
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
                    <AppStatus variant="success">{{ t('Активен') }}</AppStatus>
                  </p>
                  <DialogFooter
                    ><DialogClose as-child
                      ><AppButton variant="secondary">{{ t('Закрыть') }}</AppButton></DialogClose
                    ></DialogFooter
                  >
                </DialogContent>
              </Dialog>
            </div>
            <FormInput label="Поиск" :model-value="t('Лампа')" readonly />
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead scope="col">{{ t('Название') }}</TableHead>
                  <TableHead scope="col">{{ t('Статус') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow class="goadmin-data-row goadmin-selected-row">
                  <TableCell>{{ t('Настольная лампа') }}</TableCell>
                  <TableCell
                    ><AppStatus variant="success">{{ t('Активен') }}</AppStatus></TableCell
                  >
                </TableRow>
                <TableRow class="goadmin-data-row">
                  <TableCell>{{ t('Подвесная лампа') }}</TableCell>
                  <TableCell
                    ><AppStatus variant="warning">{{ t('Черновик') }}</AppStatus></TableCell
                  >
                </TableRow>
              </TableBody>
            </Table>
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
    </div>
    <p v-if="lowContrast" role="status" class="text-sm text-text-primary">
      {{ t('Цвет ссылки сливается с поверхностью карточки. Можно выбрать другой оттенок.') }}
    </p>
  </div>
</template>
