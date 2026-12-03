<script setup lang="ts">
import { t } from '@/i18n'

import type { DialogContentEmits, DialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'
import { usePreviewPaint } from '@/appearance/preview'

defineOptions({ inheritAttrs: false })

const props = defineProps<DialogContentProps & { class?: HTMLAttributes['class'] }>()
const emits = defineEmits<DialogContentEmits>()

const delegatedProps = reactiveOmit(props, 'class')

const forwarded = useForwardPropsEmits(delegatedProps, emits)
const previewOverlayStyle = usePreviewPaint('dialogOverlay')
const previewContentStyle = usePreviewPaint('dialogContent')
</script>

<template>
  <DialogPortal>
    <DialogOverlay
      data-ui="dialog"
      data-part="overlay"
      :style="previewOverlayStyle"
      class="fixed inset-0 z-50 bg-[var(--goadmin-dialog-overlay,var(--color-overlay))] data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0"
    />
    <DialogContent
      data-ui="dialog"
      data-part="content"
      :style="previewContentStyle"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'fixed left-1/2 top-1/2 z-50 grid w-[calc(100%-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2 gap-4 rounded-[var(--goadmin-dialog-radius,var(--radius-xl))] border border-[var(--goadmin-dialog-border,var(--color-border))] bg-[var(--goadmin-dialog-bg,var(--color-card))] text-[var(--goadmin-dialog-text,var(--color-card-foreground))] p-[var(--goadmin-dialog-padding,1.5rem)] shadow-[var(--goadmin-dialog-shadow,0_10px_15px_-3px_rgb(0_0_0/0.1),0_4px_6px_-4px_rgb(0_0_0/0.1))] duration-200 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[state=closed]:slide-out-to-left-1/2 data-[state=closed]:slide-out-to-top-[48%] data-[state=open]:slide-in-from-left-1/2 data-[state=open]:slide-in-from-top-[48%]',
          props.class,
        )
      "
    >
      <slot />

      <DialogClose
        data-ui="dialog"
        data-part="close"
        class="absolute right-4 top-4 rounded-[var(--goadmin-control-radius,4px)] opacity-70 ring-offset-background transition-opacity hover:opacity-100 focus-visible:opacity-100 focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2 disabled:cursor-not-allowed data-[state=open]:bg-accent data-[state=open]:text-muted-foreground"
      >
        <X class="w-4 h-4" />
        <span class="sr-only">{{ t('core.ui.Close', 'Close') }}</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
