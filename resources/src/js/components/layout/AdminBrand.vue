<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ThemeMode } from '@/appearance/canvas'
import { appearance } from '@/appearance/state'
import { t } from '@/i18n'
const props = defineProps<{
  preview?: { name: string; mode: ThemeMode; logos: Readonly<Record<ThemeMode, string>> }
}>()
const name = computed(() => props.preview?.name ?? appearance.brand.name)
const logo = computed(() => {
  const mode = props.preview?.mode ?? (appearance.dark ? 'dark' : 'light')
  const logos = props.preview?.logos ?? {
    light: appearance.brand.logoLightUrl,
    dark: appearance.brand.logoDarkUrl,
  }
  return logos[mode] || logos[mode === 'dark' ? 'light' : 'dark']
})
const failed = ref(false)
watch(logo, () => {
  failed.value = false
})
</script>
<template>
  <span data-ui="admin-brand" class="flex min-w-0 items-center gap-3">
    <img
      v-if="logo && !failed"
      :src="logo"
      alt=""
      class="h-9 w-9 shrink-0 rounded-lg object-contain"
      @error="failed = true"
    />
    <span
      v-else
      class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-primary/20 bg-primary/10 font-semibold text-primary"
      aria-hidden="true"
      >{{ (name || 'A').slice(0, 1) }}</span
    >
    <span class="truncate text-sm font-semibold text-text-primary">{{ name || t('Админка') }}</span>
  </span>
</template>
