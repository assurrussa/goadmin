<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import AppHead from '@admin-core/components/layout/AppHead.vue'

defineOptions({ name: 'NavigationReportDetail' })
defineProps<{ returnHref: string }>()
</script>

<template>
  <AppHead title="Activity detail" />
  <section class="space-y-4">
    <h1 class="text-xl font-semibold">Activity detail</h1>
    <Link :href="returnHref" class="goadmin-link underline">Back to activity report</Link>
  </section>
</template>
