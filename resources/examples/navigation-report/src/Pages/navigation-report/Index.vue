<script setup lang="ts">
import { computed } from 'vue'
import { Link } from '@inertiajs/vue3'
import AppHead from '@admin-core/components/layout/AppHead.vue'
import { withNavigationReturn, type NavigationSource } from '@admin-core/navigation'

defineOptions({ name: 'NavigationReportIndex' })
const props = defineProps<{ period: string }>()
const source: NavigationSource = {
  path: '/navigation-report',
  queryKeys: ['period'],
  fallback: '/navigation-report',
}
const detail = computed(() =>
  withNavigationReturn(
    '/navigation-report/detail',
    source,
    source.path + '?' + new URLSearchParams({ period: props.period }),
  ),
)
</script>

<template>
  <AppHead title="Activity report" />
  <section class="space-y-4">
    <h1 class="text-xl font-semibold">Activity report</h1>
    <p>Period: {{ period }}</p>
    <nav aria-label="Report period" class="flex gap-4">
      <Link href="/navigation-report?period=week" class="goadmin-link underline">Week</Link>
      <Link href="/navigation-report?period=month" class="goadmin-link underline">Month</Link>
    </nav>
    <Link :href="detail" class="goadmin-link underline">Activity detail</Link>
  </section>
</template>
