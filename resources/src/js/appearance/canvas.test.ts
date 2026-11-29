import { expect, it } from 'vitest'
import { defaultSurface, mergeSurfaceDraft, readSurface, surfaceTokens } from './canvas'

it('resolves safe CSS per mode and drops incomplete or untrusted values', () => {
  const brand = defaultSurface()
  brand.linkColor = { light: '#120033', dark: '' }
  brand.canvasBackground.light = { mode: 'gradient', color: '#DDEEFF', colorEnd: '#AACCFF' }
  expect(surfaceTokens(brand, 'light')).toEqual({
    '--goadmin-brand-link-color': '#120033',
    '--goadmin-brand-canvas-bg': '#DDEEFF',
    '--goadmin-brand-canvas-image': 'linear-gradient(135deg in srgb, #DDEEFF, #AACCFF)',
  })
  expect(surfaceTokens(brand, 'dark')).toEqual({})
  brand.canvasBackground.light.colorEnd = 'url(example)'
  expect(readSurface(brand).canvasBackground.light.mode).toBe('inherit')
  expect(surfaceTokens(brand, 'light')).toEqual({ '--goadmin-brand-link-color': '#120033' })
})

it('rebases complete groups per mode and preserves current values for legacy recovery', () => {
  const base = defaultSurface(),
    draft = defaultSurface(),
    current = defaultSurface()
  current.linkColor.dark = '#AABBCC'
  current.canvasBackground.light = { mode: 'gradient', color: '#AAAAAA', colorEnd: '#BBBBBB' }
  mergeSurfaceDraft(current, {}, {})
  expect(current.linkColor.dark).toBe('#AABBCC')
  draft.canvasBackground.light = { mode: 'gradient', color: '#CCCCCC', colorEnd: '' }
  mergeSurfaceDraft(current, draft, base)
  expect(current.canvasBackground.light).toEqual(draft.canvasBackground.light)
  expect(current.linkColor.dark).toBe('#AABBCC')
})
