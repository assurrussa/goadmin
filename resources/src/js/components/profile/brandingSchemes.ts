import { type BrandSurface } from '@/appearance/canvas'
import { oceanAccent } from '@/appearance/brand'

import type { PaletteID } from '@/appearance/palettes'

type SchemeColors = BrandSurface & { accentColor: string; accentColorEnd: string }
function scheme(
  paletteId: Exclude<PaletteID, ''>,
  name: string,
  accent: string,
  lightLink: string,
  darkLink: string,
  lightCanvas: string,
  darkCanvas: string,
  end = '',
) {
  const colors: SchemeColors = {
    paletteId,
    accentColor: accent,
    accentColorEnd: end,
    linkColor: { light: lightLink, dark: darkLink },
    canvasBackground: {
      light: { mode: 'solid', color: lightCanvas, colorEnd: '' },
      dark: { mode: 'solid', color: darkCanvas, colorEnd: '' },
    },
  }
  return { name, colors }
}
export const brandingSchemes = [
  scheme(
    'ocean',
    'Ocean',
    oceanAccent.start,
    '#194E86',
    '#AFD9FF',
    '#F3F8FD',
    '#172535',
    oceanAccent.end,
  ),
  scheme('graphite', 'Graphite', '#475569', '#35445A', '#CAD8E8', '#F6F7F9', '#20252D'),
  scheme('emerald', 'Emerald', '#137358', '#14543F', '#A4E4C7', '#F0F8F4', '#172B26'),
  scheme('violet', 'Violet', '#7040A2', '#623089', '#DFC5FF', '#F8F4FC', '#282032'),
  scheme('mono', 'Mono', '#444444', '#353535', '#D8D8D8', '#F6F6F6', '#232323'),
]
