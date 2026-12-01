<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { router } from '@inertiajs/vue3'
import { ArrowRight, CircleAlert, ClipboardCheck, Clock } from 'lucide-vue-next'
import AppHead from '@/components/layout/AppHead.vue'
import AppButton from '@/components/ui/AppButton.vue'
import AppCard from '@/components/ui/AppCard.vue'
import { adminFetch } from '@/http'
import { formatDateTime, t } from '@/i18n'

interface ReviewLink {
  href: string
  label: string
}

const props = defineProps<{
  title: string
  description: string
  confirmLabel: string
  path: string
  requestID: string
  status: string
  expiresAt: string
  recordID: string
  revision: string
  fields: { label: string; value: string }[] | null
  changes?: { label: string; before: string; after: string; translateValues?: boolean }[] | null
  result: Record<string, string> | null
  receiptLink?: ReviewLink | null
  parentLink?: ReviewLink | null
}>()
const busy = ref(false)
const status = ref(props.status)
const result = ref(props.result)
const receiptLink = ref(props.receiptLink)
const parentLink = ref(props.parentLink)
const outcome = ref<HTMLElement>()
const nextLink = computed(() =>
  status.value === 'succeeded' ? receiptLink.value : parentLink.value,
)
const notice = ref('')
let lookup: AbortController | undefined
onBeforeUnmount(() => lookup?.abort())
const labels: Record<string, string> = {
  succeeded: 'Action completed.',
  declined: 'Proposal declined.',
  expired: 'Proposal expired.',
  conflict: 'The record changed. Create a new proposal to review the current version.',
}
async function checkResult() {
  if (busy.value || status.value !== 'unknown') return
  busy.value = true
  lookup = new AbortController()
  try {
    const response = await adminFetch(props.path, {
      method: 'GET',
      headers: { Accept: 'text/html, application/xhtml+xml', 'X-Inertia': 'true' },
      cache: 'no-store',
      redirect: 'error',
      handlesTransportFailure: true,
      signal: lookup.signal,
    })
    if (!response.ok || response.headers.get('X-Inertia') !== 'true') throw new Error()
    const page = await response.json()
    if (
      page?.component !== 'agent/ActionReview' ||
      page.props?.requestID !== props.requestID ||
      page.props?.path !== props.path ||
      !(page.props.status === 'pending' || Object.hasOwn(labels, page.props.status))
    )
      throw new Error()
    lookup.signal.throwIfAborted()
    // Install the authenticated GET result without navigating to an upstream error
    // or issuing a second request that could fail after this one succeeded.
    router.replace({ component: page.component, url: props.path, props: page.props })
  } catch {
    notice.value = 'Could not check the result. Try checking this request again.'
  } finally {
    busy.value = false
  }
}
async function decide(decision: 'approve' | 'decline', event: MouseEvent) {
  const decisionButton = event.currentTarget
  if (busy.value || status.value !== 'pending') return
  busy.value = true
  notice.value = ''
  try {
    const response = await adminFetch(props.path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ decision }),
      redirect: 'error',
      handlesTransportFailure: true,
    })
    if (!response.ok) throw new Error()
    const data = await response.json()
    if (data.request_id !== props.requestID || !Object.hasOwn(labels, data.status))
      throw new Error()
    status.value = data.status
    receiptLink.value = data.receiptLink
    parentLink.value = data.parentLink
    result.value = data.result
  } catch {
    status.value = 'unknown'
    notice.value = 'The result is unknown. Check the original request.'
  } finally {
    const restoreFocus =
      document.activeElement === decisionButton || document.activeElement === document.body
    busy.value = false
    await nextTick()
    if (restoreFocus) outcome.value?.focus()
  }
}
</script>
<template>
  <AppHead :title="t(title)" />
  <section aria-labelledby="review-title" class="mx-auto min-w-0 max-w-4xl space-y-5">
    <header class="flex items-start gap-3">
      <span
        aria-hidden="true"
        class="grid size-11 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary sm:size-12"
      >
        <ClipboardCheck class="size-5 sm:size-6" />
      </span>
      <div class="min-w-0 space-y-1">
        <h1 id="review-title" class="text-2xl font-semibold leading-tight wrap-anywhere">
          {{ t(title) }}
        </h1>
        <p v-if="status === 'pending'" class="max-w-[62ch] text-sm text-text-secondary">
          {{ t(description) }}
        </p>
      </div>
    </header>

    <AppCard v-if="status === 'pending'" class="gap-0 overflow-hidden py-0">
      <div class="space-y-5 px-4 py-5 sm:p-6">
        <dl v-if="fields?.length" class="space-y-3">
          <div v-for="(field, index) in fields" :key="index" class="min-w-0">
            <dt class="text-sm font-medium text-text-secondary">{{ t(field.label) }}</dt>
            <dd class="whitespace-pre-wrap wrap-anywhere">{{ field.value }}</dd>
          </div>
        </dl>
        <dl
          v-if="changes?.length"
          class="divide-y divide-border-primary rounded-xl border border-border-primary bg-secondary/40"
        >
          <div v-for="(change, index) in changes" :key="index" class="space-y-2 p-3 sm:p-4">
            <dt class="text-sm font-semibold">{{ t(change.label) }}</dt>
            <dd
              class="grid min-w-0 gap-2 text-sm sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] sm:gap-4"
            >
              <div class="min-w-0">
                <span class="block text-text-secondary">{{ t('Current value') }}</span>
                <span class="whitespace-pre-wrap wrap-anywhere">{{
                  change.translateValues ? t(change.before) : change.before
                }}</span>
              </div>
              <ArrowRight
                class="hidden size-4 self-center text-text-secondary sm:block"
                aria-hidden="true"
              />
              <div class="min-w-0">
                <span class="block text-text-secondary">{{ t('After confirmation') }}</span>
                <span class="font-medium whitespace-pre-wrap wrap-anywhere">{{
                  change.translateValues ? t(change.after) : change.after
                }}</span>
              </div>
            </dd>
          </div>
        </dl>
        <p class="flex flex-wrap gap-x-3 gap-y-1 text-sm text-text-secondary">
          <span class="wrap-anywhere">{{ t('Record') }} {{ recordID }}</span>
          <span class="wrap-anywhere">{{ t('Revision') }} {{ revision }}</span>
        </p>
      </div>
      <div
        class="flex flex-col gap-3 border-t border-border-primary bg-secondary/30 px-4 py-4 sm:px-6"
      >
        <p class="flex items-start gap-2 text-sm text-text-secondary">
          <Clock class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span
            >{{ t('Confirm before') }}
            <time :datetime="expiresAt">{{ formatDateTime(expiresAt) }}</time></span
          >
        </p>
        <div class="flex flex-wrap gap-2" :aria-busy="busy">
          <AppButton
            class="whitespace-normal"
            :disabled="busy"
            @click="decide('approve', $event)"
            >{{ t(confirmLabel) }}</AppButton
          >
          <AppButton
            variant="secondary"
            class="whitespace-normal"
            :disabled="busy"
            @click="decide('decline', $event)"
            >{{ t('Decline proposal') }}</AppButton
          >
        </div>
      </div>
    </AppCard>

    <AppCard v-else class="gap-3 p-4 sm:p-6">
      <template v-if="labels[status]">
        <p ref="outcome" tabindex="-1" role="status" class="font-semibold">
          {{ t(labels[status]) }}
        </p>
        <dl v-if="status === 'succeeded'" class="space-y-2">
          <div v-for="(value, key) in result" :key="key">
            <dt class="text-sm text-text-secondary">{{ t(String(key)) }}</dt>
            <dd class="wrap-anywhere">{{ value }}</dd>
          </div>
        </dl>
        <a
          v-if="nextLink"
          :href="nextLink.href"
          class="goadmin-link inline-flex min-w-0 items-center gap-1.5 self-start text-sm underline"
        >
          <span class="wrap-anywhere">{{ t(nextLink.label) }}</span>
          <ArrowRight class="size-4 shrink-0" aria-hidden="true" />
        </a>
      </template>
      <template v-else-if="notice">
        <p ref="outcome" tabindex="-1" role="alert" class="flex items-start gap-2">
          <CircleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span>{{ t(notice) }}</span>
        </p>
        <a
          :href="path"
          class="goadmin-link self-start underline"
          :aria-busy="busy"
          @click.left.exact.prevent="checkResult"
          >{{ t('Check result') }}</a
        >
      </template>
    </AppCard>

    <p class="wrap-anywhere text-sm text-text-secondary">UUID {{ requestID }}</p>
  </section>
</template>
