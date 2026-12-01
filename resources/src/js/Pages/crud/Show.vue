<script setup lang="ts">
import { Card, CardContent, CardFooter } from '@/components/ui/card'
defineOptions({ name: 'CrudShowPage' })
import { computed, ref } from 'vue'
import { Link, router, usePage } from '@inertiajs/vue3'
import { t } from '@/i18n'
import { recordFieldValue } from '@/lib/recordFieldValue'
import AppHead from '@/components/layout/AppHead.vue'
import PageActionBar from '@/components/layout/PageActionBar.vue'
import AppButton from '@/components/ui/AppButton.vue'
import Field from '@/crud/Field.vue'
import { displayFieldValue } from '@/crud/display'
import ActionDialog from '@/crud/ActionDialog.vue'
import { useConfirmation } from '@/composables/useConfirmation'
import {
  crudReturnHref,
  crudRecordHref,
  withCrudDetailOrigin,
  crudValue,
  type CrudResource,
  type CrudViewRecord,
  type CrudPermissions,
} from '@/crud'
const props = defineProps<{
  resource: CrudResource
  record: CrudViewRecord
  permissions: CrudPermissions
}>()
const page = usePage()
const mutating = ref(false)
const confirming = ref(false)
const confirm = useConfirmation()
const actionDialog = ref<InstanceType<typeof ActionDialog>>()
const listHref = computed(() =>
  crudReturnHref(
    props.resource.basePath,
    page.url,
    props.resource.returnToFilter,
    props.resource.returnQueryKeys,
  ),
)
const visibleCommands = computed(() =>
  props.resource.actions.filter((action) => props.record.actions?.includes(action.key)),
)
const error = computed(() => (page.props.errors as Record<string, string> | undefined)?.form)
function imageSource(key: string) {
  const value = recordFieldValue(props.record.data, key)
  if (typeof value !== 'string' || !value.startsWith('/uploads/')) return undefined
  const segments = value.slice('/uploads/'.length).split('/')
  if (segments.some((part) => !/^[\w.-]+$/.test(part) || part === '.' || part === '..'))
    return undefined
  if (!/\.(png|jpe?g|gif|webp|avif|bmp|ico)$/i.test(segments.at(-1) ?? '')) return undefined
  return value
}

async function run(key: string) {
  if (mutating.value || confirming.value) return
  const action = props.resource.actions.find((action) => action.key === key)
  if (key !== 'delete' && !action) return
  if (!props.record.actions?.includes(key)) return
  const basePath = props.resource.basePath
  const id = props.record.id
  const revision = props.record.revision
  if (!revision) return
  const returnTo = listHref.value
  if (action?.params?.length) {
    actionDialog.value?.open(action, { ...props.record, revision }, returnTo)
    return
  }
  confirming.value = true
  try {
    await confirm(
      {
        title: action?.description ? action.confirmation || action.label : undefined,
        message:
          action?.description ||
          action?.confirmation ||
          (key === 'delete'
            ? 'Вы уверены, что хотите удалить запись?'
            : 'Вы уверены, что хотите выполнить действие?'),
        confirmLabel: action?.label || 'Удалить',
        variant: key === 'delete' ? 'danger' : 'primary',
      },
      () => {
        if (
          mutating.value ||
          props.resource.basePath !== basePath ||
          props.record.id !== id ||
          props.record.revision !== revision
        )
          return
        const base = `${basePath}/records/${encodeURIComponent(id)}`
        const suffix = returnTo === basePath ? '' : `?${new URLSearchParams({ returnTo })}`
        const data = { _revision: revision }
        const onStart = () => {
          mutating.value = true
        }
        const onFinish = () => {
          mutating.value = false
        }
        if (key === 'delete') router.delete(base + suffix, { data, onStart, onFinish })
        else
          router.post(`${base}/actions/${encodeURIComponent(key)}${suffix}`, data, {
            onStart,
            onFinish,
          })
      },
    )
  } finally {
    confirming.value = false
  }
}
</script>
<template>
  <AppHead :title="resource.title" />
  <ActionDialog
    v-if="resource.actions.some((item) => item.params?.length)"
    ref="actionDialog"
    :resource="resource"
    :record-id="record.id"
  />
  <PageActionBar
    :back-href="listHref"
    :back-text="t('К списку')"
    :label="t('Просмотр')"
    :use-history="false"
  />
  <h1 class="text-2xl font-semibold tracking-tight">
    {{ t(resource.title) }}
    <span class="break-all font-normal text-text-secondary">#{{ record.id }}</span>
  </h1>
  <p v-if="resource.description" class="text-sm text-text-secondary">
    {{ t(resource.description) }}
  </p>
  <p v-if="error" role="alert" class="mb-4 text-error">{{ t(error) }}</p>
  <Card class="goadmin-record overflow-hidden">
    <CardContent class="pt-[var(--goadmin-card-padding,1.5rem)]">
      <dl class="grid gap-6 sm:grid-cols-2">
        <div
          class="min-w-0"
          v-for="field in resource.fields.filter((field) => field.read)"
          :key="field.key"
        >
          <Field
            v-if="field.type === 'custom'"
            :field="field"
            :model-value="crudValue(recordFieldValue(record.data, field.key))"
            readonly
            disabled
          />
          <template v-else
            ><dt class="text-sm text-text-secondary">
              {{ t(field.label)
              }}<span v-if="field.description" class="block text-xs">{{
                t(field.description)
              }}</span>
            </dt>
            <dd class="mt-1 whitespace-pre-wrap break-words">
              <template v-if="field.type === 'image'">
                <img
                  v-if="imageSource(field.key)"
                  :src="imageSource(field.key)"
                  :alt="t(field.label)"
                  :data-crud-image="field.key"
                  class="max-h-60 max-w-full rounded-lg object-contain"
                />
                <span v-else>—</span>
              </template>
              <template v-else>{{
                displayFieldValue(field, recordFieldValue(record.data, field.key))
              }}</template>
            </dd></template
          >
        </div>
      </dl>
    </CardContent>
    <CardFooter
      v-if="
        record.revision &&
        (visibleCommands.length ||
          record.actions?.includes('edit') ||
          record.actions?.includes('delete'))
      "
      class="goadmin-record-footer py-3"
      :inert="mutating || undefined"
      :aria-busy="mutating"
    >
      <AppButton v-if="record.actions?.includes('edit')" as-child>
        <Link
          :href="
            withCrudDetailOrigin(
              crudRecordHref(
                resource.basePath,
                record.id,
                true,
                listHref,
                resource.returnToFilter,
                resource.returnQueryKeys,
              ),
            )
          "
        >
          {{ t('Редактировать') }}
        </Link>
      </AppButton>
      <AppButton
        v-for="action in visibleCommands"
        :key="action.key"
        variant="secondary"
        :disabled="mutating"
        @click="run(action.key)"
        >{{ t(action.label) }}</AppButton
      >
      <AppButton
        v-if="record.actions?.includes('delete')"
        variant="danger"
        :disabled="mutating"
        @click="run('delete')"
        >{{ t('Удалить') }}</AppButton
      >
    </CardFooter>
  </Card>
</template>
