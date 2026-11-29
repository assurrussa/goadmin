<template>
  <AppButton
    :type="type"
    :variant="variant"
    :size="size"
    :loading="loading"
    :disabled="disabled"
    :fullWidth="fullWidth"
    :rounded="rounded"
    :aria-label="loading ? loadingText : undefined"
    @click="handleClick"
  >
    <span class="inline-grid place-items-center">
      <span
        class="inline-flex items-center gap-2 [grid-area:1/1]"
        :class="{ invisible: loading }"
        :aria-hidden="loading || undefined"
      >
        <span v-if="$slots.leftIcon" class="shrink-0" :class="iconSizeClasses"
          ><slot name="leftIcon"
        /></span>
        <slot />
        <span v-if="$slots.rightIcon" class="shrink-0" :class="iconSizeClasses"
          ><slot name="rightIcon"
        /></span>
      </span>
      <!-- Reserve the larger of the two labels for both states. Only the
           active status is exposed to the accessibility tree. -->
      <span
        :aria-hidden="!loading || undefined"
        class="inline-flex items-center gap-2 [grid-area:1/1]"
        :class="{ invisible: !loading }"
      >
        <svg
          aria-hidden="true"
          fill="none"
          viewBox="0 0 24 24"
          :class="[iconSizeClasses, { 'animate-spin motion-reduce:animate-none': loading }]"
        >
          <circle
            class="opacity-25"
            cx="12"
            cy="12"
            r="10"
            stroke="currentColor"
            stroke-width="4"
          />
          <path
            class="opacity-75"
            fill="currentColor"
            d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
          />
        </svg>
        <span v-if="loading">{{ loadingText }}</span>
        <span v-else :data-label="loadingText" class="after:content-[attr(data-label)]" />
      </span>
    </span>
  </AppButton>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/components/ui/AppButton.vue'

interface Props {
  type?: 'button' | 'submit' | 'reset'
  variant?: 'primary' | 'secondary' | 'danger' | 'success' | 'warning' | 'ghost' | 'outline'
  size?: 'xs' | 'sm' | 'md' | 'lg' | 'xl'
  loading?: boolean
  disabled?: boolean
  loadingText?: string
  fullWidth?: boolean
  rounded?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  type: 'button',
  variant: 'primary',
  size: 'md',
  loading: false,
  disabled: false,
  loadingText: 'Загрузка...',
  fullWidth: false,
  rounded: false,
})

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()

// Icon size classes
const iconSizeClasses = computed(() => {
  const sizes = {
    xs: 'w-3 h-3',
    sm: 'w-4 h-4',
    md: 'w-4 h-4',
    lg: 'w-5 h-5',
    xl: 'w-5 h-5',
  }
  return sizes[props.size]
})

// Event handlers
const handleClick = (event: MouseEvent) => {
  if (!props.disabled && !props.loading) {
    emit('click', event)
  }
}
</script>
