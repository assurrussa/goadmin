<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { t } from '@/i18n'
import AdminForm from './AdminForm.vue'
import FormButton from './FormButton.vue'
import PageActionBar from '@/components/layout/PageActionBar.vue'
import AppButton from '@/components/ui/AppButton.vue'
import { Card, CardContent, CardFooter } from '@/components/ui/card'

const props = defineProps<{
  form: { errors: Record<string, string>; processing: boolean; isDirty?: boolean }
  fields: string[]
  returnHref: string
  cancelHref?: string
  label: string
  canSaveAndReturn?: boolean
  submitDisabled?: boolean
  novalidate?: boolean
}>()
const emit = defineEmits<{ submit: [event: Event, returnToList?: boolean] }>()

function submit(event: Event) {
  const submitter = (event as SubmitEvent).submitter
  if (props.canSaveAndReturn && submitter?.hasAttribute('data-save-and-return'))
    emit('submit', event, true)
  else emit('submit', event)
}
</script>

<template>
  <div :inert="form.processing || undefined">
    <PageActionBar
      :back-href="returnHref"
      :back-text="t('К списку')"
      :label="label"
      :use-history="false"
    />
  </div>
  <Card class="goadmin-record overflow-hidden">
    <AdminForm :form="form" :fields="fields" :novalidate="novalidate" warn-unsaved @submit="submit">
      <CardContent class="space-y-5 pt-[var(--goadmin-card-padding,1.5rem)]"><slot /></CardContent>
      <template #actions>
        <CardFooter class="goadmin-record-footer py-3" :inert="form.processing || undefined">
          <slot name="actions">
            <AppButton as-child variant="secondary" :disabled="form.processing">
              <Link :href="cancelHref ?? returnHref">{{ t('Отмена') }}</Link>
            </AppButton>
            <FormButton
              type="submit"
              variant="primary"
              :loading="form.processing"
              :disabled="submitDisabled"
              :loading-text="t('Сохранение...')"
              >{{ t('Сохранить') }}</FormButton
            >
            <FormButton
              v-if="canSaveAndReturn"
              type="submit"
              variant="secondary"
              :disabled="form.processing || submitDisabled"
              data-save-and-return
              >{{ t('Сохранить и вернуться к списку') }}</FormButton
            >
          </slot>
        </CardFooter>
      </template>
    </AdminForm>
  </Card>
</template>
