import type { ThemeMode } from './canvas'

const paletteIds = ['ocean', 'graphite', 'emerald', 'violet', 'mono'] as const
export type PaletteID = (typeof paletteIds)[number] | ''

export function isPaletteId(value: unknown): value is PaletteID {
  return value === '' || paletteIds.some((id) => id === value)
}

type NeutralRoles = Record<
  | 'background'
  | 'surface'
  | 'muted'
  | 'card'
  | 'hover'
  | 'popover'
  | 'text'
  | 'secondary-text'
  | 'tertiary-text'
  | 'disabled-text'
  | 'border'
  | 'divider'
  | 'input',
  string
>

function light(hue: number, tint: number): NeutralRoles {
  const tone = (s: number, l: number) => `${hue} ${(tint * s) / 100}% ${l}%`
  return {
    background: tone(42, 96),
    surface: tone(45, 98),
    muted: tone(38, 91),
    card: '0 0% 100%',
    hover: tone(50, 95),
    popover: '0 0% 100%',
    text: tone(30, 15),
    'secondary-text': tone(25, 32),
    'tertiary-text': tone(18, 37),
    'disabled-text': tone(15, 60),
    border: tone(38, 82),
    divider: tone(30, 91),
    input: tone(32, 51),
  }
}

function dark(hue: number, tint: number): NeutralRoles {
  const tone = (s: number, l: number) => `${hue} ${(tint * s) / 100}% ${l}%`
  return {
    background: tone(70, 12),
    surface: tone(70, 15),
    muted: tone(58, 20),
    card: tone(72, 16),
    hover: tone(68, 22),
    popover: tone(72, 19),
    text: tone(20, 94),
    'secondary-text': tone(27, 78),
    'tertiary-text': tone(24, 69),
    'disabled-text': tone(20, 53),
    border: tone(64, 30),
    divider: tone(55, 25),
    input: tone(48, 51),
  }
}

const neutralProfiles = {
  ocean: { light: light(210, 100), dark: dark(214, 56) },
  graphite: { light: light(216, 25), dark: dark(216, 22) },
  emerald: { light: light(158, 38), dark: dark(158, 45) },
  violet: { light: light(270, 36), dark: dark(270, 36) },
  mono: { light: light(0, 0), dark: dark(0, 0) },
} satisfies Record<Exclude<PaletteID, ''>, Record<ThemeMode, NeutralRoles>>

const slotPrefix = '--goadmin-palette-'
export const paletteSlots = [
  ...Object.keys(neutralProfiles.ocean.light).map((role) => slotPrefix + role),
  slotPrefix + 'control-bg',
  slotPrefix + 'table-bg',
]

export function neutralPalette(id: PaletteID | undefined, mode: ThemeMode): Record<string, string> {
  if (!id) return {}
  const roles = neutralProfiles[id][mode]
  return {
    ...Object.fromEntries(Object.entries(roles).map(([role, color]) => [slotPrefix + role, color])),
    [slotPrefix + 'control-bg']: `hsl(${roles.surface})`,
    [slotPrefix + 'table-bg']: `hsl(${roles.surface})`,
  }
}
