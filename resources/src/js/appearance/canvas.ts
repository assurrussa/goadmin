import { isPaletteId, neutralPalette, type PaletteID } from './palettes'

export type ThemeMode = 'light' | 'dark'
type ThemePair<T> = Record<ThemeMode, T>
export interface Canvas {
  mode: 'inherit' | 'solid' | 'gradient'
  color: string
  colorEnd: string
}
export interface BrandSurface {
  paletteId: PaletteID
  linkColor: ThemePair<string>
  canvasBackground: ThemePair<Canvas>
}

export const themeModes = ['light', 'dark'] as const
export const validHex = (value: unknown): value is string =>
  typeof value === 'string' && /^#[\da-f]{6}$/i.test(value)
export const inheritCanvas = (): Canvas => ({ mode: 'inherit', color: '', colorEnd: '' })
export const defaultSurface = (): BrandSurface => ({
  paletteId: '',
  linkColor: { light: '', dark: '' },
  canvasBackground: { light: inheritCanvas(), dark: inheritCanvas() },
})

export function isCanvas(value: unknown, draft = false): value is Canvas {
  if (!value || typeof value !== 'object') return false
  const { mode, color, colorEnd } = value as Canvas
  if (typeof color !== 'string' || typeof colorEnd !== 'string') return false
  const colorIsValid = (text: string) => (draft ? text.length <= 7 : validHex(text))
  if (mode === 'solid') return colorIsValid(color) && colorEnd === ''
  if (mode === 'gradient') return colorIsValid(color) && colorIsValid(colorEnd)
  return mode === 'inherit' && color === '' && colorEnd === ''
}

export function readSurface(brand: Partial<BrandSurface>): BrandSurface {
  const surface = defaultSurface()
  if (isPaletteId(brand.paletteId)) surface.paletteId = brand.paletteId
  for (const mode of themeModes) {
    const link = brand.linkColor?.[mode]
    if (validHex(link)) surface.linkColor[mode] = link
    const bg = brand.canvasBackground?.[mode]
    if (isCanvas(bg)) surface.canvasBackground[mode] = { ...bg }
  }
  return surface
}

export function surfaceTokens(
  brand: Partial<BrandSurface>,
  mode: ThemeMode,
): Record<string, string> {
  const tokens = neutralPalette(brand.paletteId, mode)
  const link = brand.linkColor?.[mode]
  if (validHex(link)) tokens['--goadmin-brand-link-color'] = link
  const bg = brand.canvasBackground?.[mode]
  if (isCanvas(bg) && bg.mode !== 'inherit') {
    tokens['--goadmin-brand-canvas-bg'] = bg.color
    tokens['--goadmin-brand-canvas-image'] =
      bg.mode === 'solid' ? 'none' : `linear-gradient(135deg in srgb, ${bg.color}, ${bg.colorEnd})`
  }
  return tokens
}

export function mergeSurfaceDraft(
  target: BrandSurface,
  edited: Partial<BrandSurface>,
  base: Partial<BrandSurface>,
) {
  if (edited.paletteId !== undefined && edited.paletteId !== base.paletteId)
    target.paletteId = edited.paletteId
  for (const mode of themeModes) {
    const link = edited.linkColor?.[mode]
    if (link !== undefined && link !== base.linkColor?.[mode]) target.linkColor[mode] = link
    const old = base.canvasBackground?.[mode]
    const bg = edited.canvasBackground?.[mode]
    if (bg && (bg.mode !== old?.mode || bg.color !== old.color || bg.colorEnd !== old.colorEnd))
      target.canvasBackground[mode] = { ...bg }
  }
}
