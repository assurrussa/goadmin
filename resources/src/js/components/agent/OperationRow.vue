<script setup lang="ts">
import type { Component } from 'vue'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

defineProps<{
  icon: Component
  iconTone: string
  policyLabel?: string
  description?: string
  descriptionId?: string
}>()
</script>

<template>
  <div
    class="grid grid-cols-[2rem_minmax(0,1fr)_auto] items-start gap-x-2 sm:grid-cols-[2.25rem_minmax(0,1fr)_auto] sm:gap-x-3"
  >
    <div class="grid min-h-9 place-items-center">
      <slot name="selection" />
    </div>
    <div class="flex min-w-0 items-start gap-2 sm:gap-3">
      <Tooltip v-if="policyLabel">
        <TooltipTrigger as-child>
          <button
            type="button"
            :aria-label="policyLabel"
            class="grid size-7 shrink-0 place-items-center rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:size-9"
            :class="iconTone"
          >
            <component :is="icon" class="size-4" aria-hidden="true" />
          </button>
        </TooltipTrigger>
        <TooltipContent :collision-padding="12" class="max-w-60 whitespace-normal">
          {{ policyLabel }}
        </TooltipContent>
      </Tooltip>
      <span
        v-else
        aria-hidden="true"
        class="grid size-7 shrink-0 place-items-center rounded-lg sm:size-9"
        :class="iconTone"
      >
        <component :is="icon" class="size-4" />
      </span>
      <div class="min-w-0 space-y-1 pt-1">
        <slot name="title" />
        <p
          v-if="description"
          :id="descriptionId"
          class="text-sm text-text-secondary [overflow-wrap:anywhere]"
        >
          {{ description }}
        </p>
        <slot />
      </div>
    </div>
    <slot name="actions" />
  </div>
</template>
