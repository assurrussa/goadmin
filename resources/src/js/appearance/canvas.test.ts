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

it('retains server palette for old recovery and carries explicit palette edits', () => {
  const target = { ...defaultSurface(), paletteId: 'graphite' as const }
  mergeSurfaceDraft(target, { linkColor: { light: '#123456', dark: '' } }, {})
  expect(target.paletteId).toBe('graphite')
  const edited = { paletteId: '' as const }
  mergeSurfaceDraft(target, edited, { paletteId: 'graphite' })
  expect(target.paletteId).toBe('')
  expect(readSurface({ paletteId: 'ocean' }).paletteId).toBe('ocean')
})

it('derives neutral role tokens for each palette and mode and leaves inheritance intact', () => {
  const ids = ['ocean', 'graphite', 'emerald', 'violet', 'mono'] as const
  const tones = ids.map((paletteId) => {
    const light = surfaceTokens({ paletteId }, 'light')
    const dark = surfaceTokens({ paletteId }, 'dark')
    expect(Object.keys(light)).toEqual(Object.keys(dark))
    expect(light['--goadmin-palette-text']).not.toBe(dark['--goadmin-palette-text'])
    return dark['--goadmin-palette-card']
  })
  expect(new Set(tones).size).toBe(ids.length)
  expect(surfaceTokens({}, 'dark')).toEqual({})
})
