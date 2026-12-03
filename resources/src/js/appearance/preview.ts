import { inject, type ComputedRef, type CSSProperties, type InjectionKey } from 'vue'

// A floating preview outlives the DOM ancestry of its trigger. Keep the same
// resolved colors on every portalled part while preserving its normal placement.
export const previewPaint: InjectionKey<ComputedRef<CSSProperties>> = Symbol('branding-preview')

export function usePreviewPaint() {
  return inject(previewPaint, undefined)
}
