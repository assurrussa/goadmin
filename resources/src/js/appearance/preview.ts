import { computed, inject, type ComputedRef, type CSSProperties, type InjectionKey } from 'vue'

const menuTokens = [
  '--goadmin-menu-bg',
  '--goadmin-menu-text',
  '--goadmin-menu-border',
  '--goadmin-menu-content-radius',
  '--goadmin-menu-shadow',
]

// These are the stable hooks on the portalled surfaces in the branding sample.
export const previewFloatingParts = {
  dialogOverlay: { ui: 'dialog', part: 'overlay', tokens: ['--goadmin-dialog-overlay'] },
  dialogContent: {
    ui: 'dialog',
    part: 'content',
    tokens: [
      '--goadmin-dialog-bg',
      '--goadmin-dialog-text',
      '--goadmin-dialog-border',
      '--goadmin-dialog-radius',
      '--goadmin-dialog-padding',
      '--goadmin-dialog-shadow',
    ],
  },
  selectContent: { ui: 'select', part: 'content', tokens: menuTokens },
  dropdownContent: { ui: 'dropdown-menu', part: 'content', tokens: menuTokens },
  dropdownSubContent: { ui: 'dropdown-menu', part: 'sub-content', tokens: menuTokens },
}

type PreviewFloatingPart = keyof typeof previewFloatingParts
export type PreviewFloatingStyles = Partial<Record<PreviewFloatingPart, Record<string, string>>>

// A floating preview outlives the DOM ancestry of its trigger. Keep the same
// resolved colors on every portalled part while preserving its normal placement.
export const previewPaint: InjectionKey<
  ComputedRef<{ base: CSSProperties; floating: PreviewFloatingStyles }>
> = Symbol('branding-preview')

export function usePreviewPaint(part: PreviewFloatingPart) {
  const paint = inject(previewPaint, undefined)
  return paint && computed(() => ({ ...paint.value.base, ...paint.value.floating[part] }))
}
