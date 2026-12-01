<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { ArrowLeft, Cable, KeyRound } from 'lucide-vue-next'
import { t } from '@/i18n'

defineProps<{ mode: 'remote' | 'shift'; title: string; description: string }>()
</script>

<template>
  <header class="space-y-3">
    <Link href="/agent-connections" class="goadmin-link inline-flex items-center gap-1.5 text-sm">
      <ArrowLeft class="size-4" aria-hidden="true" />
      {{ t('Agent connections') }}
    </Link>
    <div class="flex min-w-0 items-start gap-3">
      <span
        aria-hidden="true"
        class="grid size-11 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary sm:size-12"
      >
        <component :is="mode === 'remote' ? Cable : KeyRound" class="size-5 sm:size-6" />
      </span>
      <div class="min-w-0 space-y-1">
        <h1 class="text-2xl font-semibold leading-tight text-text-primary">{{ t(title) }}</h1>
        <p class="max-w-[62ch] text-sm text-text-secondary">{{ t(description) }}</p>
        <slot />
      </div>
    </div>
  </header>
</template>
