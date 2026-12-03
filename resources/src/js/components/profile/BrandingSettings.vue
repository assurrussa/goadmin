<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, useId, watch } from 'vue'
import { adminFetch } from '@/http'
import { appearance, paintAppearance } from '@/appearance/state'
import {
  clearBrandingRecovery,
  hasBrandingRecovery,
  registerBrandingRecovery,
  takeBrandingRecovery,
} from '@/appearance/brandingRecovery'
import {
  deriveBrandPalette,
  oceanAccent,
  previewAppearanceBase,
  readBrand,
  themePrimaryHex,
} from '@/appearance/brand'
import {
  defaultSurface,
  inheritCanvas,
  isCanvas,
  mergeSurfaceDraft,
  readSurface,
  surfaceTokens,
  themeModes,
  validHex,
  type ThemeMode,
  type Canvas,
} from '@/appearance/canvas'
import { Tabs, TabsList, TabsContent, TabsTrigger } from '@/components/ui/tabs'
import ColorPicker from './ColorPicker.vue'
import BrandingPreview from './BrandingPreview.vue'
import { brandingSchemes } from './brandingSchemes'
import { AppearanceSaveError, notifySaveFailure } from '@/appearance/saveFeedback'
import { t } from '@/i18n'
import AppButton from '@/components/ui/AppButton.vue'
import { buttonVariants } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
  DialogTrigger,
} from '@/components/ui/dialog'
const editMode = ref<ThemeMode>('light')
const draft = reactive({
  ...defaultSurface(),
  name: '',
  accentColor: '',
  accentColorEnd: '',
  logoLight: undefined as string | undefined,
  logoDark: undefined as string | undefined,
})
type AccentMode = 'project' | 'solid' | 'gradient'
const accentMode = ref<AccentMode>('project')
const accentModeOf = (brand: { accentColor: string; accentColorEnd?: string }): AccentMode =>
  brand.accentColorEnd ? 'gradient' : brand.accentColor ? 'solid' : 'project'
const accentModeId = useId()
const urls = reactive({ light: '', dark: '' })
const decoding = reactive({ light: false, dark: false })
const logoSequence = { light: 0, dark: 0 }
const decodingLogo = computed(() => decoding.light || decoding.dark)
function invalidateLogos() {
  logoSequence.light++
  logoSequence.dark++
  decoding.light = false
  decoding.dark = false
}
const version = ref(0)
const loaded = ref(false)
const resetOpen = ref(false)
const resetTrigger = ref<HTMLButtonElement>()
const brandingHeading = ref<HTMLHeadingElement>()
const projectPalette = computed(() => {
  // Project colors can change when a host stylesheet crosses a media query.
  void appearance.brandPaletteRevision
  return {
    light: deriveBrandPalette('', false),
    dark: deriveBrandPalette('', true),
    preview: { light: previewAppearanceBase('light'), dark: previewAppearanceBase('dark') },
    presetPreview: {
      light: previewAppearanceBase('light', true),
      dark: previewAppearanceBase('dark', true),
    },
    picker: themePrimaryHex(appearance.dark) || oceanAccent.start,
  }
})
const previewBase = computed(() =>
  draft.paletteId ? projectPalette.value.presetPreview : projectPalette.value.preview,
)
const pickerColor = computed(() =>
  validHex(draft.accentColor) ? draft.accentColor : projectPalette.value.picker,
)
const defaultEnd = computed(() =>
  pickerColor.value.toUpperCase() === oceanAccent.end ? oceanAccent.start : oceanAccent.end,
)
const accentPalettes = computed(() =>
  validHex(draft.accentColor)
    ? {
        light: deriveBrandPalette(draft.accentColor, false, draft.accentColorEnd),
        dark: deriveBrandPalette(draft.accentColor, true, draft.accentColorEnd),
      }
    : projectPalette.value,
)
const previewPalettes = computed(() => {
  return {
    light: {
      ...accentPalettes.value.light,
      ...previewBase.value.light.surface,
      ...surfaceTokens(draft, 'light'),
    },
    dark: {
      ...accentPalettes.value.dark,
      ...previewBase.value.dark.surface,
      ...surfaceTokens(draft, 'dark'),
    },
  }
})

function changeCanvas(theme: ThemeMode, event: Event) {
  const mode = (event.target as HTMLSelectElement).value as Canvas['mode']
  if (mode === 'inherit') {
    draft.canvasBackground[theme] = inheritCanvas()
    return
  }
  const current = draft.canvasBackground[theme]
  draft.canvasBackground[theme] = {
    mode,
    color: current.color || (theme === 'light' ? '#F6F8FB' : '#20242B'),
    colorEnd:
      mode === 'gradient' ? current.colorEnd || (theme === 'light' ? '#E6EFF9' : '#293748') : '',
  }
}
function resetColors() {
  accentMode.value = 'project'
  draft.accentColor = ''
  draft.accentColorEnd = ''
}
function setAccentMode(event: Event) {
  const mode = (event.target as HTMLSelectElement).value
  if (mode === 'project') {
    resetColors()
    return
  }
  if (mode !== 'solid' && mode !== 'gradient') return
  accentMode.value = mode
  if (!draft.accentColor) draft.accentColor = pickerColor.value
  draft.accentColorEnd = mode === 'gradient' ? defaultEnd.value : ''
}
type ColorDraft = ReturnType<typeof defaultSurface> & {
  accentColor: string
  accentColorEnd: string
}
function copyColors(colors: ColorDraft): ColorDraft {
  return {
    paletteId: colors.paletteId,
    accentColor: colors.accentColor,
    accentColorEnd: colors.accentColorEnd,
    linkColor: { ...colors.linkColor },
    canvasBackground: {
      light: { ...colors.canvasBackground.light },
      dark: { ...colors.canvasBackground.dark },
    },
  }
}
const baseline = reactive({ ...defaultSurface(), name: '', accentColor: '', accentColorEnd: '' })
const lastScheme = ref<{ colors: ColorDraft; mode: AccentMode }>()
function selectScheme(colors: ColorDraft) {
  lastScheme.value = { colors: copyColors(draft), mode: accentMode.value }
  Object.assign(draft, copyColors(colors))
  accentMode.value = accentModeOf(colors)
}
function resetAllColors() {
  resetColors()
  Object.assign(draft, defaultSurface())
  lastScheme.value = undefined
}
function colorSummary(colors: ColorDraft) {
  const inherit = t('По настройкам проекта')
  const formatted = (first: string, second: string) =>
    [first, second].filter(Boolean).join(' → ') || inherit
  return [
    {
      label: t('Цветовая схема'),
      value:
        brandingSchemes.find((scheme) => scheme.colors.paletteId === colors.paletteId)?.name ||
        inherit,
    },
    { label: t('Акцентный цвет'), value: formatted(colors.accentColor, colors.accentColorEnd) },
    ...themeModes.flatMap((theme) => {
      const mode = t(theme === 'dark' ? 'Тёмная' : 'Светлая')
      const canvas = colors.canvasBackground[theme]
      return [
        { label: mode + ' · ' + t('Цвет ссылок'), value: colors.linkColor[theme] || inherit },
        {
          label: mode + ' · ' + t('Фон страницы'),
          value: formatted(canvas.color, canvas.colorEnd),
        },
      ]
    }),
  ]
}
const changedColors = computed(() => {
  const saved = colorSummary(baseline)
  return colorSummary(draft)
    .map((entry, index) => ({ ...entry, saved: saved[index]!.value }))
    .filter((entry) => entry.value !== entry.saved)
})
function undoScheme() {
  if (!lastScheme.value) return
  Object.assign(draft, lastScheme.value.colors)
  accentMode.value = lastScheme.value.mode
  lastScheme.value = undefined
}
const publishedConflict = ref<ReturnType<typeof readBrand>>()
const status = ref('loading')
const error = ref('')
const pending = ref(false)
let alive = true
let epoch = 0
let controller: AbortController | undefined
const permission = computed(() => appearance.brandingUpdate && !appearance.readOnly)
const session = () =>
  `${appearance.owner}:${appearance.readOnly}:${appearance.brandingRead}:${appearance.brandingUpdate}`
watch(
  session,
  () => {
    const token = ++epoch
    invalidateLogos()
    controller?.abort()
    Object.assign(draft, {
      ...defaultSurface(),
      name: '',
      accentColor: '',
      accentColorEnd: '',
      logoLight: undefined,
      logoDark: undefined,
    })
    Object.assign(baseline, { ...defaultSurface(), name: '', accentColor: '', accentColorEnd: '' })
    urls.light = ''
    urls.dark = ''
    resetOpen.value = false
    lastScheme.value = undefined
    editMode.value = 'light'
    publishedConflict.value = undefined
    accentMode.value = 'project'
    loaded.value = false
    pending.value = false
    error.value = ''
    status.value = 'unavailable'
    // Shared props update several session fields synchronously. Re-load once the
    // new permission/owner snapshot is complete, keeping late responses fenced.
    void nextTick().then(() => {
      if (alive && token === epoch && appearance.brandingRead) void load()
    })
  },
  { flush: 'sync' },
)
const unregisterRecovery = registerBrandingRecovery(() => {
  if (!loaded.value || !permission.value || !appearance.owner) return
  return {
    owner: appearance.owner,
    origin: location.origin,
    path: '/auth/profile/settings',
    created: Date.now(),
    version: version.value,
    paletteId: draft.paletteId,
    linkColor: { ...draft.linkColor },
    canvasBackground: {
      light: { ...draft.canvasBackground.light },
      dark: { ...draft.canvasBackground.dark },
    },
    name: draft.name,
    accentColor: draft.accentColor,
    accentColorEnd: draft.accentColorEnd,
    accentMode: accentMode.value === 'solid' ? 'custom-solid' : accentMode.value,
    conflict: status.value === 'conflict',
    baseline: { ...baseline },
    ...(draft.logoLight === '' ? { logoLight: '' as const } : {}),
    ...(draft.logoDark === '' ? { logoDark: '' as const } : {}),
  }
})
onUnmounted(() => {
  unregisterRecovery()
  alive = false
  invalidateLogos()
  epoch++
  controller?.abort()
})
function hydrate(brand: ReturnType<typeof readBrand>) {
  lastScheme.value = undefined
  accentMode.value = accentModeOf(brand)
  Object.assign(baseline, {
    ...readSurface(brand),
    name: brand.name,
    accentColor: brand.accentColor,
    accentColorEnd: brand.accentColorEnd || '',
  })
  version.value = brand.version
  Object.assign(draft, {
    ...readSurface(brand),
    name: brand.name,
    accentColor: brand.accentColor,
    accentColorEnd: brand.accentColorEnd || '',
    logoLight: undefined,
    logoDark: undefined,
  })
  urls.light = brand.logoLightUrl
  urls.dark = brand.logoDarkUrl
}
async function load(keep = false) {
  if (!appearance.brandingRead) {
    status.value = 'unavailable'
    return
  }
  const token = ++epoch
  status.value = 'loading'
  error.value = ''
  invalidateLogos()
  controller?.abort()
  controller = new AbortController()
  try {
    if (!keep && permission.value && hasBrandingRecovery(appearance.owner)) {
      // Verify the current cookie's actor and rights, not potentially stale history props.
      const identity = await adminFetch('/auth/profile/settings', {
        signal: controller.signal,
        cache: 'no-store',
        redirect: 'error',
        headers: { Accept: 'text/html, application/xhtml+xml', 'X-Inertia': 'true' },
      })
      if (!alive || token !== epoch) return
      if (
        !identity.ok ||
        identity.redirected ||
        identity.headers.get('x-inertia') !== 'true' ||
        !identity.headers.get('content-type')?.toLowerCase().includes('application/json')
      )
        throw new Error('Identity unavailable')
      const page = await identity.json()
      if (!alive || token !== epoch) return
      const props = page?.props
      const actor = props?.authuser?.idExact ?? props?.authuser?.id
      if (
        page?.component !== 'profile/SettingsPage' ||
        actor == null ||
        String(actor) !== appearance.owner ||
        props?.appearance?.owner !== appearance.owner ||
        props?.appearance?.unavailable === true ||
        props?.appearanceAccess?.readOnly !== false ||
        props?.appearanceAccess?.brandingRead !== true ||
        props?.appearanceAccess?.brandingUpdate !== true
      ) {
        clearBrandingRecovery()
        throw new Error('Identity or permission changed')
      }
    }
    const response = await adminFetch('/auth/branding', {
      signal: controller.signal,
      headers: { Accept: 'application/json' },
    })
    if (!response.ok) throw new AppearanceSaveError(response.status)
    const doc = await response.json()
    if (!alive || token !== epoch) return
    if (!Number.isSafeInteger(doc.version) || doc.version < 0)
      throw new Error('Invalid branding version')
    const brand = readBrand({ version: doc.version, ...doc.payload })
    let recoveryConflict = false
    if (keep) {
      lastScheme.value = undefined
      version.value = brand.version
      if (draft.name === baseline.name) draft.name = brand.name
      if (
        draft.accentColor === baseline.accentColor &&
        draft.accentColorEnd === baseline.accentColorEnd &&
        accentMode.value === accentModeOf(baseline)
      ) {
        draft.accentColor = brand.accentColor
        draft.accentColorEnd = brand.accentColorEnd || ''
        accentMode.value = accentModeOf(brand)
      }
      if (draft.logoLight === undefined) urls.light = brand.logoLightUrl
      if (draft.logoDark === undefined) urls.dark = brand.logoDarkUrl
      const merged = readSurface(brand)
      mergeSurfaceDraft(merged, draft, baseline)
      Object.assign(draft, merged)
      Object.assign(baseline, {
        ...readSurface(brand),
        name: brand.name,
        accentColor: brand.accentColor,
        accentColorEnd: brand.accentColorEnd || '',
      })
    } else {
      hydrate(brand)
      const recovery = permission.value ? takeBrandingRecovery(appearance.owner) : undefined
      if (recovery) {
        const mode =
          recovery.accentMode === 'custom-solid'
            ? 'solid'
            : (recovery.accentMode ?? accentModeOf(recovery))
        recoveryConflict = recovery.conflict === true || recovery.version !== brand.version
        // Keep the rejected version until the user explicitly accepts a fresh one.
        if (recoveryConflict) version.value = recovery.version
        mergeSurfaceDraft(draft, recovery, recovery.baseline)
        if (recovery.name !== recovery.baseline.name) draft.name = recovery.name
        if (
          recovery.accentColor !== recovery.baseline.accentColor ||
          recovery.accentColorEnd !== recovery.baseline.accentColorEnd ||
          mode !== accentModeOf(recovery.baseline)
        ) {
          draft.accentColor = recovery.accentColor
          draft.accentColorEnd = recovery.accentColorEnd || ''
          accentMode.value = mode
        }
        if (recovery.logoLight === '') {
          draft.logoLight = ''
          urls.light = ''
        }
        if (recovery.logoDark === '') {
          draft.logoDark = ''
          urls.dark = ''
        }
      }
    }
    loaded.value = true
    publishedConflict.value = recoveryConflict ? brand : undefined
    status.value = recoveryConflict ? 'conflict' : 'ready'
    error.value = ''
  } catch {
    if (alive && token === epoch) {
      status.value = 'error'
      error.value = 'Не удалось загрузить бренд.'
    }
  }
}
onMounted(() => load())
async function logo(variant: 'light' | 'dark', event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !permission.value) return
  const token = epoch
  const sequence = ++logoSequence[variant]
  decoding[variant] = true
  const current = () => alive && token === epoch && sequence === logoSequence[variant]
  try {
    if (!['image/png', 'image/jpeg'].includes(file.type) || file.size > 512 * 1024)
      throw new Error()
    const data = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result))
      reader.onerror = reject
      reader.readAsDataURL(file)
    })
    await new Promise<void>((resolve, reject) => {
      const image = new Image()
      image.onload = () =>
        image.width > 0 && image.height > 0 && image.width <= 1024 && image.height <= 1024
          ? resolve()
          : reject()
      image.onerror = reject
      image.src = data
    })
    if (!current()) return
    draft[variant === 'light' ? 'logoLight' : 'logoDark'] = data.slice(data.indexOf(',') + 1)
    urls[variant] = data
    error.value = ''
  } catch {
    if (current()) error.value = 'Выберите PNG или JPEG до 512 КиБ и 1024×1024.'
  } finally {
    if (current()) decoding[variant] = false
  }
}
function clearLogo(variant: 'light' | 'dark') {
  logoSequence[variant]++
  decoding[variant] = false
  draft[variant === 'light' ? 'logoLight' : 'logoDark'] = ''
  urls[variant] = ''
}
function confirmReset() {
  resetOpen.value = false
  void apply(true)
}
function restoreResetFocus(event: Event) {
  const trigger = resetTrigger.value
  const target = trigger?.disabled ? brandingHeading.value : trigger
  if (!target) return
  event.preventDefault()
  target.focus()
}
async function apply(reset = false) {
  if (
    decodingLogo.value ||
    !loaded.value ||
    !permission.value ||
    ['saving', 'conflict', 'loading', 'unavailable'].includes(status.value)
  )
    return
  if (
    !reset &&
    ((accentMode.value !== 'project' && !validHex(draft.accentColor)) ||
      (accentMode.value === 'gradient' && !validHex(draft.accentColorEnd)) ||
      themeModes.some(
        (m) =>
          (draft.linkColor[m] !== '' && !validHex(draft.linkColor[m])) ||
          !isCanvas(draft.canvasBackground[m]),
      ))
  ) {
    error.value = 'Укажите HEX-цвет в формате #RRGGBB.'
    return
  }
  const token = ++epoch
  invalidateLogos()
  status.value = 'saving'
  error.value = ''
  controller?.abort()
  controller = new AbortController()
  try {
    const response = await adminFetch('/auth/branding', {
      method: 'PUT',
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        version: version.value,
        ...draft,
        reset,
        paletteId: !reset && draft.paletteId !== baseline.paletteId ? draft.paletteId : undefined,
        linkColor:
          !reset && themeModes.some((m) => draft.linkColor[m] !== baseline.linkColor[m])
            ? draft.linkColor
            : undefined,
        canvasBackground:
          !reset &&
          themeModes.some((m) => {
            const value = draft.canvasBackground[m],
              old = baseline.canvasBackground[m]
            return (
              value.mode !== old.mode ||
              value.color !== old.color ||
              value.colorEnd !== old.colorEnd
            )
          })
            ? draft.canvasBackground
            : undefined,
      }),
    })
    if (!alive || token !== epoch) return
    if (response.status === 409) {
      status.value = 'conflict'
      publishedConflict.value = undefined
      try {
        const latest = await adminFetch('/auth/branding', {
          signal: controller.signal,
          cache: 'no-store',
          headers: { Accept: 'application/json' },
        })
        if (latest.ok) {
          const current = await latest.json()
          if (alive && token === epoch && Number.isSafeInteger(current.version))
            publishedConflict.value = readBrand({ version: current.version, ...current.payload })
        }
      } catch {
        // A failed comparison keeps the rejected draft and its version intact.
      }
      return
    }
    if (!response.ok) throw new AppearanceSaveError(response.status)
    const doc = await response.json()
    if (!alive || token !== epoch) return
    const brand = readBrand({ version: doc.version, ...doc.payload })
    hydrate(brand)
    pending.value = doc.pending === true
    if (!pending.value && brand.version >= appearance.brand.version) {
      appearance.brand = brand
      paintAppearance()
    }
    status.value = 'saved'
  } catch (cause) {
    if (alive && token === epoch) {
      status.value = 'error'
      error.value = notifySaveFailure(cause)
    }
  }
}
</script>
<template>
  <section
    aria-labelledby="branding-title"
    class="min-w-0 space-y-6 rounded-xl border border-border-primary bg-card p-6"
  >
    <div>
      <h2 id="branding-title" ref="brandingHeading" tabindex="-1" class="text-xl font-semibold">
        {{ t('Бренд админки') }}
      </h2>
      <p class="mt-2 text-sm text-text-secondary">
        {{
          t(
            'Название, логотипы, акцент, ссылки и фон общие для всех пользователей. Предпросмотр виден только вам.',
          )
        }}
      </p>
    </div>
    <p v-if="status === 'loading'" role="status">{{ t('Загружаем...') }}</p>
    <div class="grid min-w-0 items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(16rem,1fr)]">
      <fieldset
        :disabled="!loaded || !permission || ['loading', 'saving', 'unavailable'].includes(status)"
        class="min-w-0 space-y-6"
      >
        <div class="space-y-3">
          <h3 class="font-semibold">{{ t('Название') }}</h3>
          <label class="flex flex-col gap-2 text-sm font-medium"
            >{{ t('Название админки')
            }}<input
              v-model="draft.name"
              maxlength="80"
              class="appearance-select min-w-0 w-full rounded-lg border px-3"
          /></label>
        </div>
        <div class="space-y-4 border-t border-border-secondary pt-5">
          <h3 class="font-semibold">{{ t('Цветовая схема') }}</h3>
          <p class="text-sm text-text-secondary">
            {{
              t('Схема задаёт палитру поверхностей, акцент, ссылки и фон в светлой и тёмной темах.')
            }}
          </p>
          <div class="flex flex-wrap gap-2">
            <button
              v-for="scheme in brandingSchemes"
              :key="scheme.colors.paletteId"
              type="button"
              :aria-pressed="draft.paletteId === scheme.colors.paletteId"
              class="flex min-h-11 items-center gap-2 rounded-lg border border-border-primary bg-card px-3 text-sm font-medium"
              @click="selectScheme(scheme.colors)"
            >
              <span aria-hidden="true" class="flex">
                <span
                  v-for="color in [
                    scheme.colors.accentColor,
                    scheme.colors.linkColor.dark,
                    scheme.colors.canvasBackground.dark.color,
                  ]"
                  :key="color"
                  class="h-3 w-3 rounded-full border border-border-primary"
                  :style="{ backgroundColor: color }"
                />
              </span>
              {{ scheme.name }}
            </button>
          </div>
          <AppButton v-if="lastScheme" variant="secondary" size="sm" @click="undoScheme">{{
            t('Вернуть цвета до выбора схемы')
          }}</AppButton>
          <details v-if="changedColors.length" class="text-sm">
            <summary class="min-h-11 cursor-pointer py-3 underline">
              {{ t('Сравнить с сохранёнными цветами') }}
            </summary>
            <dl class="space-y-2">
              <div v-for="entry in changedColors" :key="entry.label">
                <dt class="font-medium">{{ entry.label }}</dt>
                <dd>{{ t('Сохранено') }} · {{ entry.saved }}</dd>
                <dd>{{ t('Черновик') }} · {{ entry.value }}</dd>
              </div>
            </dl>
          </details>
          <h3 class="font-semibold">{{ t('Общий акцент для обеих тем') }}</h3>
          <div class="flex flex-col gap-2 text-sm font-medium">
            <label :for="accentModeId">{{ t('Тип акцента') }}</label>
            <select
              :id="accentModeId"
              :value="accentMode"
              class="appearance-select min-w-0 w-full rounded-lg border px-3"
              @change="setAccentMode"
            >
              <option value="project">{{ t('По настройкам проекта') }}</option>
              <option value="solid">{{ t('Свой сплошной цвет') }}</option>
              <option value="gradient">{{ t('Свой градиент') }}</option>
            </select>
          </div>
          <ColorPicker
            v-if="accentMode !== 'project'"
            v-model="draft.accentColor"
            :label="t('Акцентный цвет')"
            :owner="appearance.owner"
            :fallback="pickerColor"
            :picker-label="t('Выбрать акцентный цвет')"
            part="accent-color"
          />
          <ColorPicker
            v-if="accentMode === 'gradient'"
            v-model="draft.accentColorEnd"
            :label="t('Конечный цвет градиента')"
            :owner="appearance.owner"
            :fallback="defaultEnd"
            :picker-label="t('Выбрать конечный цвет')"
            part="accent-end"
          />
          <p v-if="accentMode === 'gradient'" class="text-sm text-text-secondary">
            {{ t('Градиент 135°. Цвета заливки адаптируются для читаемости.') }}
          </p>
          <AppButton
            v-if="accentMode !== 'project'"
            variant="secondary"
            size="sm"
            @click="resetColors"
            >{{ t('Сбросить цвет') }}</AppButton
          >
        </div>
        <div class="space-y-3 border-t border-border-secondary pt-5">
          <h3 class="font-semibold">{{ t('Ссылки и фон') }}</h3>
          <Tabs v-model="editMode">
            <TabsList :aria-label="t('Редактируемая тема')">
              <TabsTrigger v-for="theme in themeModes" :key="theme" :value="theme">{{
                t(theme === 'light' ? 'Светлая' : 'Тёмная')
              }}</TabsTrigger>
            </TabsList>
            <TabsContent v-for="theme in themeModes" :key="theme" :value="theme" class="space-y-3">
              <ColorPicker
                v-model="draft.linkColor[theme]"
                :label="t('Цвет ссылок')"
                :owner="appearance.owner"
                :fallback="theme === 'dark' ? '#ADD8FF' : '#194E86'"
                :placeholder="t('По настройкам проекта')"
                part="link-color"
              />
              <AppButton
                v-if="draft.linkColor[theme]"
                variant="secondary"
                size="sm"
                @click="draft.linkColor[theme] = ''"
                >{{ t('Наследовать цвет ссылок этой темы') }}</AppButton
              >
              <label class="grid gap-2 text-sm font-medium"
                >{{ t('Фон страницы') }}
                <select
                  :value="draft.canvasBackground[theme].mode"
                  data-part="canvas-mode"
                  class="appearance-select rounded-lg border px-3"
                  @change="changeCanvas(theme, $event)"
                >
                  <option value="inherit">{{ t('По настройкам проекта') }}</option>
                  <option value="solid">{{ t('Свой сплошной цвет') }}</option>
                  <option value="gradient">{{ t('Свой градиент') }}</option>
                </select>
              </label>
              <template v-for="key in ['color', 'colorEnd'] as const" :key="key">
                <ColorPicker
                  v-if="
                    draft.canvasBackground[theme].mode === 'gradient' ||
                    (key === 'color' && draft.canvasBackground[theme].mode === 'solid')
                  "
                  v-model="draft.canvasBackground[theme][key]"
                  :label="t(key === 'color' ? 'Начальный цвет фона' : 'Конечный цвет фона')"
                  :owner="appearance.owner"
                  :fallback="theme === 'dark' ? '#293748' : '#E6EFF9'"
                  :part="'canvas-' + key"
                />
              </template>
              <AppButton
                v-if="draft.canvasBackground[theme].mode !== 'inherit'"
                variant="secondary"
                size="sm"
                @click="draft.canvasBackground[theme] = inheritCanvas()"
                >{{ t('Наследовать фон этой темы') }}</AppButton
              >
            </TabsContent>
          </Tabs>
          <AppButton variant="secondary" size="sm" @click="resetAllColors">{{
            t('Вернуть все цвета к настройкам проекта')
          }}</AppButton>
        </div>
        <div class="space-y-4 border-t border-border-secondary pt-5">
          <h3 class="font-semibold">{{ t('Логотипы') }}</h3>
          <div v-for="variant in ['light', 'dark'] as const" :key="variant" class="space-y-2">
            <label class="flex flex-col gap-2 text-sm font-medium"
              >{{ t(variant === 'light' ? 'Логотип для светлой темы' : 'Логотип для тёмной темы')
              }}<input
                type="file"
                accept="image/png,image/jpeg"
                class="min-w-0 max-w-full text-sm"
                @change="logo(variant, $event)" /></label
            ><AppButton variant="secondary" size="sm" @click="clearLogo(variant)">{{
              t('Удалить логотип')
            }}</AppButton>
          </div>
          <p class="text-sm text-text-secondary">PNG / JPEG · ≤512 {{ t('КиБ') }} · ≤1024×1024</p>
        </div>
      </fieldset>
      <div
        data-part="branding-preview"
        class="grid min-w-0 gap-4 sm:grid-cols-2 xl:grid-cols-1"
        :aria-label="t('Предпросмотр')"
      >
        <BrandingPreview
          v-for="variant in themeModes"
          :key="variant"
          :mode="variant"
          :palette="previewPalettes[variant]"
          :floating="previewBase[variant].floating"
          :name="draft.name"
          :logos="urls"
        />
      </div>
    </div>
    <p v-if="decodingLogo" role="status">{{ t('Проверяем логотип...') }}</p>
    <p v-if="error" role="alert">{{ t(error) }}</p>
    <AppButton v-if="!loaded && status === 'error'" variant="secondary" @click="load()">{{
      t('Повторить')
    }}</AppButton>
    <div v-if="status === 'conflict'" role="alert" class="space-y-3">
      <p>{{ t('Бренд изменён в другом окне. Черновик сохранён.') }}</p>
      <details v-if="publishedConflict">
        <summary class="cursor-pointer">
          {{ t('Сохранённые настройки') }} · {{ publishedConflict.version }}
        </summary>
        <dl class="mt-2 space-y-2 text-sm">
          <div>
            <dt>{{ t('Название') }}</dt>
            <dd>{{ publishedConflict.name || t('По настройкам проекта') }}</dd>
          </div>
          <div>
            <dt>{{ t('Акцентный цвет') }}</dt>
            <dd>
              {{
                [publishedConflict.accentColor, publishedConflict.accentColorEnd]
                  .filter(Boolean)
                  .join(' → ') || t('По настройкам проекта')
              }}
            </dd>
          </div>
          <div v-for="mode in themeModes" :key="mode">
            <dt>{{ t(mode === 'light' ? 'Светлая' : 'Тёмная') }}</dt>
            <dd>
              {{ t('Цвет ссылок') }} ·
              {{ publishedConflict.linkColor?.[mode] || t('По настройкам проекта') }}
            </dd>
            <dd>
              {{ t('Фон страницы') }} ·
              {{
                [
                  publishedConflict.canvasBackground?.[mode].color,
                  publishedConflict.canvasBackground?.[mode].colorEnd,
                ]
                  .filter(Boolean)
                  .join(' → ') || t('По настройкам проекта')
              }}
            </dd>
          </div>
        </dl>
      </details>
      <div class="flex flex-wrap gap-2">
        <AppButton :disabled="!permission" @click="load(true)">{{
          t('Получить новую версию для применения черновика')
        }}</AppButton
        ><AppButton variant="secondary" @click="load(false)">{{
          t('Загрузить сохранённое')
        }}</AppButton>
      </div>
    </div>
    <p v-if="status === 'saved'" role="status">
      {{
        t(
          pending
            ? 'Сохранено. Применение бренда ожидается; обновите страницу позже.'
            : 'Бренд сохранён и применён.',
        )
      }}
    </p>
    <div class="flex flex-wrap gap-3">
      <AppButton
        :disabled="
          decodingLogo ||
          !loaded ||
          !permission ||
          ['loading', 'saving', 'conflict', 'unavailable'].includes(status)
        "
        @click="apply()"
        >{{ t('Применить') }}</AppButton
      >
      <Dialog v-model:open="resetOpen">
        <DialogTrigger as-child>
          <button
            ref="resetTrigger"
            type="button"
            data-ui="button"
            data-part="root"
            :class="buttonVariants({ variant: 'secondary' })"
            :disabled="
              decodingLogo ||
              !loaded ||
              !permission ||
              ['loading', 'saving', 'conflict', 'unavailable'].includes(status)
            "
          >
            {{ t('Сбросить бренд') }}
          </button>
        </DialogTrigger>
        <DialogContent @close-auto-focus="restoreResetFocus">
          <DialogHeader>
            <DialogTitle>{{ t('Сбросить бренд для всех пользователей?') }}</DialogTitle>
            <DialogDescription>{{
              t(
                'Название, логотипы, акцент, цвета ссылок и фон вернутся к настройкам проекта для всей админки. Черновик будет удалён после успешного сброса.',
              )
            }}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <AppButton variant="secondary" @click="resetOpen = false">{{ t('Отмена') }}</AppButton>
            <AppButton :disabled="!permission || decodingLogo" @click="confirmReset">{{
              t('Подтвердить сброс')
            }}</AppButton>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  </section>
</template>
