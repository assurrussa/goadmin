import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import BrandingSettings from './BrandingSettings.vue'
import { appearance, syncAppearance, disposeAppearance, pauseAppearance } from '@/appearance/state'
import { deriveBrandPalette, emptyBrand } from '@/appearance/brand'
import { installStockBrandStyles } from '@/appearance/brand.fixture'
const fetch = vi.hoisted(() => vi.fn())
const notifyError = vi.hoisted(() => vi.fn())
vi.mock('@/appearance/brand', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/appearance/brand')>()),
  themePrimaryHex: (dark: boolean) => (dark ? '#aabbcc' : '#112233'),
}))
vi.mock('@/composables/useNotifications', () => ({
  useNotifications: () => ({ error: notifyError }),
}))
vi.mock('@/http', () => ({
  adminFetch: (...args: unknown[]) => fetch(...args),
}))
let app: ReturnType<typeof createApp> | undefined
const brand = (name = 'Live', color = '#2563eb', version = 1, pending = false) => ({
  version,
  payload: { name, accentColor: color, logoLightUrl: '', logoDarkUrl: '' },
  pending,
})
const result = (data: unknown, status = 200) => ({
  ok: status < 400,
  status,
  json: async () => data,
})
const verified = (owner = '1', update = true) => ({
  ok: true,
  redirected: false,
  headers: new Headers({ 'X-Inertia': 'true', 'Content-Type': 'application/json' }),
  json: async () => ({
    component: 'profile/SettingsPage',
    props: {
      authuser: { idExact: owner },
      appearance: { owner },
      appearanceAccess: { readOnly: false, brandingRead: true, brandingUpdate: update },
    },
  }),
})
const flush = async () => {
  for (let i = 0; i < 10; i++) await Promise.resolve()
  await nextTick()
}
async function mount() {
  const root = document.createElement('div')
  app = createApp(BrandingSettings)
  document.body.append(root)
  app.mount(root)
  await flush()
  return root
}
function unmountApp() {
  app?.unmount()
  app = undefined
}
function input(root: HTMLElement, index: number, value: string) {
  const field = root.querySelectorAll('input')[index]!
  field.value = value
  field.dispatchEvent(new Event('input', { bubbles: true }))
}
function click(root: HTMLElement, text: string) {
  const button = [...root.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === text,
  )!
  button.click()
}
function selectMode(root: HTMLElement, value: string) {
  const select = root.querySelector('select')!
  select.value = value
  select.dispatchEvent(new Event('change', { bubbles: true }))
}
beforeEach(() => {
  fetch.mockReset()
  notifyError.mockReset()
  appearance.brand = { ...emptyBrand }
  syncAppearance({
    props: {
      authuser: { id: '1' },
      appearance: {
        owner: '1',
        version: 0,
        payload: {
          schemaVersion: 1,
          theme: 'light',
          locale: 'ru',
          density: 'default',
        },
      },
      branding: { version: 1, name: 'Live', accentColor: '#2563eb' },
      appearanceAccess: { brandingRead: true, brandingUpdate: true },
    },
  })
  fetch.mockResolvedValueOnce(result(brand()))
})
afterEach(() => {
  app?.unmount()
  app = undefined
  disposeAppearance()
  vi.unstubAllGlobals()
  sessionStorage.clear()
  document.body.replaceChildren()
})
it.each([401, 403, 419])(
  'shows %s save failure, keeps the brand draft and never replays',
  async (status) => {
    const root = await mount()
    input(root, 0, 'Unsaved brand')
    fetch.mockResolvedValueOnce(result({}, status))
    click(root, 'Применить')
    await flush()
    expect((root.querySelector('input') as HTMLInputElement).value).toBe('Unsaved brand')
    expect(appearance.brand.name).toBe('Live')
    expect(root.textContent).toContain(status === 403 ? 'Нет доступа' : 'Сеанс или защита')
    expect(notifyError).toHaveBeenCalledTimes(1)
    expect(notifyError.mock.calls[0]?.[0]).toContain('Изменения остаются на странице.')
    await flush()
    expect(fetch).toHaveBeenCalledTimes(2) // initial read and exactly one PUT
  },
)

it('keeps name and accent preview isolated until explicit successful Apply', async () => {
  const root = await mount()
  const accent = document.documentElement.style.getPropertyValue('--color-primary')
  input(root, 0, 'Preview')
  input(root, 1, '#eeddff')
  await nextTick()
  expect(root.textContent).toContain('Preview')
  expect(appearance.brand.name).toBe('Live')
  expect(document.documentElement.style.getPropertyValue('--color-primary')).toBe(accent)
  fetch.mockResolvedValueOnce(result(brand('Preview', '#eeddff', 2)))
  click(root, 'Применить')
  await flush()
  expect(appearance.brand.name).toBe('Preview')
  expect(JSON.parse(fetch.mock.calls[1]![1].body)).toEqual({
    version: 1,
    name: 'Preview',
    accentColor: '#eeddff',
    accentColorEnd: '',
    reset: false,
  })
})

it('labels the accent mode without including its option text', async () => {
  fetch.mockResolvedValueOnce(result(brand()))
  const root = await mount()
  const select = root.querySelector('select')!
  expect([...select.labels!].map((label) => label.textContent?.trim())).toEqual(['Тип акцента'])
})
it('retains conflicting draft and merges untouched fresh fields before explicit reapply', async () => {
  const root = await mount()
  input(root, 0, 'Draft')
  fetch.mockResolvedValueOnce(result({}, 409))
  click(root, 'Применить')
  await flush()
  expect(root.textContent).toContain('Черновик сохранён')
  fetch.mockResolvedValueOnce(result(brand('Other', '#113355', 5)))
  click(root, 'Получить новую версию для применения черновика')
  await flush()
  expect(root.querySelector('input')!.value).toBe('Draft')
  fetch.mockResolvedValueOnce(result(brand('Draft', '#113355', 6)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    version: 5,
    name: 'Draft',
    accentColor: '#113355',
  })
})
it('shows committed pending notice while retaining the last applied shared brand', async () => {
  const root = await mount()
  input(root, 0, 'Pending')
  fetch.mockResolvedValueOnce(result(brand('Pending', '#2563eb', 2, true)))
  click(root, 'Применить')
  await flush()
  expect(root.textContent).toContain('Сохранено. Применение бренда ожидается')
  expect(appearance.brand.name).toBe('Live')
})
it('aborts and ignores late application after session owner changes', async () => {
  const root = await mount()
  input(root, 0, 'Private draft')
  let finish!: (data: unknown) => void
  fetch.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = resolve
    }),
  )
  click(root, 'Применить')
  await nextTick()
  const signal = fetch.mock.calls[1]![1].signal
  appearance.owner = '2'
  expect(signal.aborted).toBe(true)
  finish(result(brand('Private draft', '#2563eb', 2)))
  await flush()
  expect(appearance.brand.name).toBe('Live')
  expect(root.textContent).not.toContain('Private draft')
})
it('sends explicit empty logo for removal and reset through the same CAS API', async () => {
  const root = await mount()
  click(root, 'Удалить логотип')
  fetch.mockResolvedValueOnce(result(brand('', '', 2)))
  click(root, 'Сбросить бренд')
  await flush()
  click(document.body, 'Подтвердить сброс')
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body)).toMatchObject({
    version: 1,
    logoLight: '',
    reset: true,
  })
})

function deferredLogos(root: HTMLElement) {
  const readers: Array<{ result: string; onload: (() => void) | null }> = []
  const images: Array<{
    width: number
    height: number
    onload: (() => void) | null
    src: string
  }> = []
  vi.stubGlobal(
    'FileReader',
    class {
      result = ''
      onload: (() => void) | null = null
      onerror = null
      readAsDataURL() {
        readers.push(this)
      }
    },
  )
  vi.stubGlobal(
    'Image',
    class {
      width = 100
      height = 100
      onload: (() => void) | null = null
      onerror = null
      src = ''
      constructor() {
        images.push(this)
      }
    },
  )
  return {
    readers,
    images,
    select: () => {
      const field = root.querySelector<HTMLInputElement>('input[type=file]')!
      Object.defineProperty(field, 'files', {
        configurable: true,
        value: [new File(['png'], 'logo.png', { type: 'image/png' })],
      })
      field.dispatchEvent(new Event('change', { bubbles: true }))
    },
    read: async (index: number, data: string) => {
      readers[index]!.result = 'data:image/png;base64,' + data
      readers[index]!.onload?.()
      await flush()
    },
    decode: async (index: number) => {
      images[index]!.onload?.()
      await flush()
    },
  }
}
it('blocks Apply through file read and image decode, then sends raw base64', async () => {
  const root = await mount()
  const files = deferredLogos(root)
  files.select()
  await nextTick()
  const apply = [...root.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Применить',
  )!
  expect(apply.disabled).toBe(true)
  apply.click()
  expect(fetch).toHaveBeenCalledTimes(1)
  await files.read(0, 'aGVsbG8=')
  expect(apply.disabled).toBe(true)
  await files.decode(0)
  expect(apply.disabled).toBe(false)
  fetch.mockResolvedValueOnce(result(brand('Live', '#2563eb', 2)))
  apply.click()
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body).logoLight).toBe('aGVsbG8=')
})
it('keeps the newest logo when earlier image decode completes last', async () => {
  const root = await mount()
  const files = deferredLogos(root)
  files.select()
  await files.read(0, 'b2xk')
  files.select()
  await files.read(1, 'bmV3')
  await files.decode(1)
  await files.decode(0)
  fetch.mockResolvedValueOnce(result(brand('Live', '#2563eb', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body).logoLight).toBe('bmV3')
})
it('does not restore a cleared logo when its outstanding image decode completes', async () => {
  const root = await mount()
  const files = deferredLogos(root)
  files.select()
  await files.read(0, 'b2xk')
  click(root, 'Удалить логотип')
  await files.decode(0)
  expect(root.querySelectorAll('img')).toHaveLength(0)
  fetch.mockResolvedValueOnce(result(brand('Live', '#2563eb', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body).logoLight).toBe('')
})

it('loads permitted branding in read-only role preview while disabling mutations', async () => {
  appearance.readOnly = true
  const root = await mount()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(root.textContent).not.toContain('Загружаем...')
  expect(root.querySelector('input')!.value).toBe('Live')
  const apply = [...root.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Применить',
  )!
  expect(apply.disabled).toBe(true)
  apply.click()
  expect(fetch).toHaveBeenCalledTimes(1)
})
it('cancels installation-wide reset without losing draft or sending HTTP', async () => {
  const root = await mount()
  input(root, 0, 'Keep this draft')
  root.querySelector<HTMLInputElement>('input')!.focus()
  const trigger = [...root.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Сбросить бренд',
  )!
  trigger.click()
  await flush()
  const dialog = document.body.querySelector<HTMLElement>('[role=dialog]')!
  expect(dialog.textContent).toContain('Сбросить бренд для всех пользователей?')
  expect(dialog.textContent).toContain('цвета ссылок и фон')
  expect(fetch).toHaveBeenCalledTimes(1)
  click(dialog, 'Отмена')
  await flush()
  await vi.waitFor(() => expect(document.activeElement).toBe(trigger))
  expect(root.querySelector('input')!.value).toBe('Keep this draft')
  expect(fetch).toHaveBeenCalledTimes(1)
})
it('keeps focus in the branding editor while a confirmed reset is saving', async () => {
  const root = await mount()
  let finish!: (response: unknown) => void
  fetch.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)))
  click(root, 'Сбросить бренд')
  await flush()
  const dialog = document.body.querySelector<HTMLElement>('[role=dialog]')!
  click(dialog, 'Подтвердить сброс')
  await flush()
  expect(fetch).toHaveBeenCalledTimes(2)
  await vi.waitFor(() => expect(document.activeElement).toBe(root.querySelector('#branding-title')))
  finish(result(brand('', '', 2)))
  await flush()
  expect(root.textContent).toContain('Бренд сохранён и применён.')
})
it('previews field, link and button in both themes without navigating or mutating root tokens', async () => {
  const root = await mount()
  const before = document.documentElement.style.cssText
  const previews = root.querySelector('[aria-label="Предпросмотр"]')!
  expect(previews.querySelectorAll('input[readonly]')).toHaveLength(2)
  expect(previews.querySelectorAll('a')).toHaveLength(2)
  expect(previews.textContent?.match(/Открыть карточку/g)).toHaveLength(2)
  const event = new MouseEvent('click', { bubbles: true, cancelable: true })
  previews.querySelector('a')!.dispatchEvent(event)
  expect(event.defaultPrevented).toBe(true)
  expect(document.documentElement.style.cssText).toBe(before)
  expect(fetch).toHaveBeenCalledTimes(1)
})

it.each(['logoLightUrl', 'logoDarkUrl'] as const)(
  'uses the saved %s as the fallback for the other preview theme',
  async (variant) => {
    const current = brand()
    const url = '/public/branding/logo.png'
    current.payload[variant] = url
    fetch.mockReset().mockResolvedValueOnce(result(current))
    const root = await mount()
    const logos = root.querySelectorAll<HTMLImageElement>('[data-part="branding-preview"] img')
    expect(Array.from(logos, (logo) => new URL(logo.src).pathname)).toEqual([url, url])
  },
)

it('measures the preview link against the card surface', async ({ onTestFinished }) => {
  const css = document.createElement('style')
  css.textContent = `
    [data-part="branding-preview"] .goadmin-link { color: #fff; }
    [data-part="branding-preview"] [data-ui="card"] { background-color: #eee; }
    [data-part="branding-preview"] .dark [data-ui="card"] { background-color: #222; }
  `
  document.head.append(css)
  onTestFinished(() => css.remove())
  const root = await mount()
  const [light, dark] = root.querySelectorAll('[data-part="branding-preview"] > div')
  expect(light?.querySelector('[role="status"]')?.textContent).toContain('Цвет ссылки сливается')
  expect(dark?.querySelector('[role="status"]')).toBeNull()
})

it('retains applied branding across stale history props and accepts a newer publication', async () => {
  const root = await mount()
  input(root, 0, 'Fresh')
  fetch.mockResolvedValueOnce(result(brand('Fresh', '#113355', 2)))
  click(root, 'Применить')
  await flush()
  const color = document.documentElement.style.getPropertyValue('--color-primary')
  const shared = (version: number, name: string) => ({
    props: {
      authuser: { id: '1' },
      appearance: { owner: '1', version: 0, payload: appearance.saved },
      branding: { version, name, accentColor: '#2563eb' },
      appearanceAccess: { brandingRead: true, brandingUpdate: true },
    },
  })
  syncAppearance(shared(1, 'Old'))
  expect(appearance.brand.name).toBe('Fresh')
  expect(appearance.brand.version).toBe(2)
  expect(document.documentElement.style.getPropertyValue('--color-primary')).toBe(color)
  syncAppearance(shared(3, 'New publication'))
  expect(appearance.brand.name).toBe('New publication')
})
it('previews Ocean by theme and applies it live when switching to project colors', async ({
  onTestFinished,
}) => {
  onTestFinished(installStockBrandStyles())
  const root = await mount()
  selectMode(root, 'project')
  await nextTick()
  const panels = root.querySelector('[aria-label="Предпросмотр"]')!.children
  for (const dark of [false, true]) {
    const panel = panels[Number(dark)] as HTMLElement
    const expected = deriveBrandPalette('#38BDF8', dark, '#1E3A8A')
    expect(panel.style.getPropertyValue('--color-primary')).toBe(expected['--color-primary'])
    expect(panel.style.getPropertyValue('--goadmin-primary-image')).toBe(
      expected['--goadmin-primary-image'],
    )
  }
  expect(root.querySelector('[data-picker^="accent-"] input[type=color]')).toBeNull()
  fetch.mockResolvedValueOnce(result(brand('Live', '', 2)))
  click(root, 'Применить')
  await flush()
  expect(document.documentElement.style.getPropertyValue('--color-primary')).toBe(
    deriveBrandPalette('#38BDF8', false, '#1E3A8A')['--color-primary'],
  )
})

it('does not replace a newer shared brand when an older successful PUT body resolves late', async () => {
  const root = await mount()
  input(root, 0, 'Saved version two')
  let finish!: (value: unknown) => void
  fetch.mockResolvedValueOnce({
    ok: true,
    status: 200,
    json: () =>
      new Promise((resolve) => {
        finish = resolve
      }),
  })
  click(root, 'Применить')
  await flush()
  syncAppearance({
    props: {
      authuser: { id: '1' },
      appearance: { owner: '1', version: 0, payload: appearance.saved },
      appearanceAccess: { brandingRead: true, brandingUpdate: true },
      branding: { version: 3, name: 'Newest', accentColor: '#113355' },
    },
  })
  const liveColor = document.documentElement.style.getPropertyValue('--color-primary')
  finish(brand('Saved version two', '#2563eb', 2))
  await flush()
  expect(appearance.brand).toMatchObject({ version: 3, name: 'Newest' })
  expect(document.documentElement.style.getPropertyValue('--color-primary')).toBe(liveColor)
})
it('reloads a kept-mounted editor through a read-only preview roundtrip and permits writes only after exit', async () => {
  const root = await mount()
  fetch.mockResolvedValueOnce(result(brand('Preview snapshot', '#113355', 2)))
  appearance.readOnly = true
  await flush()
  expect(root.querySelector('input')!.value).toBe('Preview snapshot')
  const apply = [...root.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Применить',
  )!
  expect(apply.disabled).toBe(true)
  apply.click()
  expect(fetch).toHaveBeenCalledTimes(2)
  fetch.mockResolvedValueOnce(result(brand('Editable snapshot', '#113355', 3)))
  appearance.readOnly = false
  await flush()
  expect(root.querySelector('input')!.value).toBe('Editable snapshot')
  expect(apply.disabled).toBe(false)
  input(root, 0, 'After preview')
  fetch.mockResolvedValueOnce(result(brand('After preview', '#113355', 4)))
  apply.click()
  await flush()
  expect(JSON.parse(fetch.mock.calls[3]![1].body)).toMatchObject({
    version: 3,
    name: 'After preview',
  })
})
it('fences late branding GET bodies across an owner transition while reloading the mounted editor', async () => {
  const root = await mount()
  let finish!: (value: unknown) => void
  fetch.mockResolvedValueOnce({
    ok: true,
    status: 200,
    json: () =>
      new Promise((resolve) => {
        finish = resolve
      }),
  })
  appearance.readOnly = true
  await flush()
  const oldSignal = fetch.mock.calls[1]![1].signal
  fetch.mockResolvedValueOnce(result(brand('New owner snapshot', '#113355', 3)))
  appearance.owner = '2'
  await flush()
  expect(oldSignal.aborted).toBe(true)
  expect(root.querySelector('input')!.value).toBe('New owner snapshot')
  finish(brand('Old private response', '#2563eb', 2))
  await flush()
  expect(root.querySelector('input')!.value).toBe('New owner snapshot')
  expect(root.textContent).not.toContain('Old private response')
})

it('initializes an explicit solid color from the current theme and syncs picker and HEX', async () => {
  fetch.mockReset()
  fetch.mockResolvedValueOnce(result(brand('Live', '')))
  const root = await mount()
  expect(root.querySelector('select')!.value).toBe('project')
  expect(root.querySelector('[data-picker^="accent-"] input[type=color]')).toBeNull()
  appearance.dark = true
  await nextTick()
  selectMode(root, 'solid')
  await nextTick()
  const hex = root.querySelectorAll<HTMLInputElement>('input')[1]!
  const picker = root.querySelector<HTMLInputElement>('[data-picker^="accent-"] input[type=color]')!
  expect(hex.value).toBe('#aabbcc')
  expect(picker.value).toBe('#aabbcc')
  picker.value = '#123456'
  picker.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(hex.value).toBe('#123456')
  hex.value = '#abcdef'
  hex.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(picker.value).toBe('#abcdef')
  hex.value = 'invalid'
  hex.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  click(root, 'Применить')
  await flush()
  expect(root.textContent).toContain('Укажите HEX-цвет')
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('resets only the accent draft and preserves name and logos on save', async () => {
  const root = await mount()
  input(root, 0, 'Keep title')
  click(root, 'Сбросить цвет')
  await nextTick()
  expect(root.querySelector('select')!.value).toBe('project')
  expect(root.querySelector('[data-picker^="accent-"] input[type=color]')).toBeNull()
  fetch.mockResolvedValueOnce(result(brand('Keep title', '', 2)))
  click(root, 'Применить')
  await flush()
  const payload = JSON.parse(fetch.mock.calls[1]![1].body)
  expect(payload).toEqual({
    version: 1,
    name: 'Keep title',
    accentColor: '',
    accentColorEnd: '',
    reset: false,
  })
  expect(appearance.brand.accentColor).toBe('')
})

it('resetting the accent keeps a pending uploaded logo and edited name', async () => {
  const root = await mount()
  input(root, 0, 'Keep title')
  const files = deferredLogos(root)
  files.select()
  await files.read(0, 'cG5n')
  await files.decode(0)
  click(root, 'Сбросить цвет')
  fetch.mockResolvedValueOnce(result(brand('Keep title', '', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body)).toMatchObject({
    name: 'Keep title',
    accentColor: '',
    logoLight: 'cG5n',
    reset: false,
  })
})

function restoreActor(id: string, canUpdate = true) {
  syncAppearance({
    props: {
      authuser: { id },
      appearance: {
        owner: id,
        version: 1,
        payload: { schemaVersion: 1, theme: 'light', locale: 'ru', density: 'default' },
      },
      appearanceAccess: { brandingRead: true, brandingUpdate: canUpdate },
    },
  })
}

it('restores only the same actor draft against fresh branding without replaying a PUT', async () => {
  const root = await mount()
  input(root, 0, 'Unsaved title')
  input(root, 1, '#123456')
  click(root, 'Удалить логотип')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand('New server title', '#abcdef', 9)))
  const restored = await mount()
  expect(restored.querySelectorAll<HTMLInputElement>('input')[0]!.value).toBe('Unsaved title')
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#123456')
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
  expect(restored.textContent).toContain('Черновик сохранён')
  fetch.mockResolvedValueOnce(result(brand('New server title', '#abcdef', 9)))
  click(restored, 'Получить новую версию для применения черновика')
  await flush()
  fetch.mockResolvedValueOnce(result(brand('Unsaved title', '#123456', 10)))
  click(restored, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    version: 9,
    name: 'Unsaved title',
    accentColor: '#123456',
    logoLight: '',
    reset: false,
  })
})

it('recovers an unfinished gradient mode even when both colors match the solid baseline', async () => {
  const root = await mount()
  input(root, 0, 'Unsaved gradient')
  const mode = root.querySelector('select')!
  mode.value = 'gradient'
  mode.dispatchEvent(new Event('change'))
  await flush()
  input(root, 3, '')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand()))
  const restored = await mount()
  expect(restored.querySelector('select')!.value).toBe('gradient')
  expect(restored.querySelectorAll<HTMLInputElement>('input')[3]!.value).toBe('')
  click(restored, 'Применить')
  await flush()
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
  expect(restored.textContent).toContain('Укажите HEX-цвет')
  input(restored, 3, '#123456')
  fetch.mockResolvedValueOnce(
    result({
      ...brand('Unsaved gradient', '#2563eb', 2),
      payload: {
        ...brand().payload,
        name: 'Unsaved gradient',
        accentColorEnd: '#123456',
      },
    }),
  )
  click(restored, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    name: 'Unsaved gradient',
    accentColor: '#2563eb',
    accentColorEnd: '#123456',
  })
})

it('keeps unfinished gradient mode while explicitly refreshing a conflicting draft', async () => {
  const root = await mount()
  input(root, 0, 'Draft')
  fetch.mockResolvedValueOnce(result({}, 409))
  click(root, 'Применить')
  await flush()
  const mode = root.querySelector('select')!
  mode.value = 'gradient'
  mode.dispatchEvent(new Event('change'))
  await flush()
  input(root, 3, '')
  fetch.mockResolvedValueOnce(result(brand('Other', '#abcdef', 2)))
  click(root, 'Получить новую версию для применения черновика')
  await flush()
  expect(root.querySelector('select')!.value).toBe('gradient')
  expect(root.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#2563eb')
  expect(root.querySelectorAll<HTMLInputElement>('input')[3]!.value).toBe('')
  click(root, 'Применить')
  await flush()
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(1)
})

it('recovers incomplete color text with unrelated edits and validates before Apply', async () => {
  const root = await mount()
  input(root, 0, 'Unsaved title')
  input(root, 1, '#12')
  click(root, 'Удалить логотип')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand()))
  const restored = await mount()
  expect(restored.querySelectorAll<HTMLInputElement>('input')[0]!.value).toBe('Unsaved title')
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#12')
  click(restored, 'Применить')
  await flush()
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
  input(restored, 1, '#123456')
  fetch.mockResolvedValueOnce(result(brand('Unsaved title', '#123456', 2)))
  click(restored, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    name: 'Unsaved title',
    accentColor: '#123456',
    logoLight: '',
  })
})

it.each([
  ['2', true],
  ['1', false],
])('discards draft for changed actor or revoked rights (%s, %s)', async (id, allowed) => {
  const root = await mount()
  input(root, 1, '#123456')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor(id, allowed)
  fetch.mockResolvedValueOnce(result(brand('Fresh', '#abcdef', 9)))
  const restored = await mount()
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#abcdef')
  expect(sessionStorage.length).toBe(0)
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
})

it('never stores uploaded logo bytes in recovery and keeps fresh server logos', async () => {
  const root = await mount()
  const files = deferredLogos(root)
  files.select()
  await files.read(0, 'cG5n')
  await files.decode(0)
  input(root, 1, '#123456')
  pauseAppearance()
  expect(JSON.stringify(sessionStorage)).not.toContain('cG5n')
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand('Live', '', 1)))
  const restored = await mount()
  fetch.mockResolvedValueOnce(result(brand('Live', '#123456', 10)))
  click(restored, 'Применить')
  await flush()
  const payload = JSON.parse(fetch.mock.calls.at(-1)![1].body)
  expect(payload.accentColor).toBe('#123456')
  expect(payload).not.toHaveProperty('logoLight')
})

it('keeps a conflict unresolved across a second reauthentication', async () => {
  const root = await mount()
  input(root, 1, '#123456')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand('New server', '#abcdef', 9)))
  const first = await mount()
  expect(first.textContent).toContain('Черновик сохранён')
  pauseAppearance()
  unmountApp()
  first.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand('New server', '#abcdef', 9)))
  const second = await mount()
  expect(second.textContent).toContain('Черновик сохранён')
  expect(second.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#123456')
  const apply = [...second.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Применить',
  )!
  expect(apply.disabled).toBe(true)
  click(second, 'Применить')
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
  fetch.mockResolvedValueOnce(result(brand('New server', '#abcdef', 9)))
  click(second, 'Получить новую версию для применения черновика')
  await flush()
  fetch.mockResolvedValueOnce(result(brand('New server', '#123456', 10)))
  click(second, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    version: 9,
    accentColor: '#123456',
  })
})

it.each([
  ['2', true],
  ['1', false],
])('does not restore when fresh server identity or update rights differ', async (owner, update) => {
  const root = await mount()
  input(root, 1, '#123456')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1') // stale history props still claim the original actor and rights
  fetch.mockResolvedValueOnce(verified(owner, update))
  const restored = await mount()
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('')
  expect(restored.textContent).toContain('Не удалось загрузить бренд')
  expect(sessionStorage.length).toBe(0)
  expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
})

it('does not restore until the identity probe succeeds, and never follows redirects', async () => {
  const root = await mount()
  input(root, 1, '#123456')
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce({
    ok: false,
    redirected: false,
    headers: new Headers(),
    json: async () => ({}),
  })
  const restored = await mount()
  const [url, init] = fetch.mock.calls.at(-1)!
  expect(url).toBe('/auth/profile/settings')
  expect(init).toMatchObject({
    cache: 'no-store',
    redirect: 'error',
    headers: { 'X-Inertia': 'true' },
  })
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('')
  expect(fetch.mock.calls.filter(([, options]) => options?.method === 'PUT')).toHaveLength(0)
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(brand('Live', '#2563eb', 1)))
  click(restored, 'Повторить')
  await flush()
  expect(restored.querySelectorAll<HTMLInputElement>('input')[1]!.value).toBe('#123456')
})

it('previews a gradient without publishing and color reset preserves the name draft', async () => {
  const root = await mount()
  input(root, 0, 'Keep name')
  expect(root.querySelectorAll('[data-picker^="accent-"] input[type=color]')).toHaveLength(1)
  const mode = root.querySelector('select')!
  mode.value = 'gradient'
  mode.dispatchEvent(new Event('change', { bubbles: true }))
  await flush()
  const end = root.querySelectorAll<HTMLInputElement>('input:not([type])')[2]!
  expect(end.value.toLowerCase()).not.toBe(
    root.querySelectorAll<HTMLInputElement>('input:not([type])')[1]!.value.toLowerCase(),
  )
  end.value = '#fefefe'
  end.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(root.querySelectorAll('[data-picker^="accent-"] input[type=color]')).toHaveLength(2)
  expect(root.querySelector('[aria-label="Предпросмотр"] > div')!.getAttribute('style')).toContain(
    'linear-gradient(135deg in srgb',
  )
  expect(appearance.brand.accentColorEnd).toBe('')
  expect(fetch.mock.calls).toHaveLength(1)
  click(root, 'Сбросить цвет')
  await flush()
  fetch.mockResolvedValueOnce(result(brand('Keep name', '', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    name: 'Keep name',
    accentColor: '',
    accentColorEnd: '',
  })
})
it('rebases and recovers the gradient pair atomically when only the end changed', async () => {
  const initial = brand('Live', '#123456', 1)
  Object.assign(initial.payload, { accentColorEnd: '#654321' })
  fetch.mockReset()
  fetch.mockResolvedValueOnce(result(initial))
  const root = await mount()
  const end = root.querySelectorAll<HTMLInputElement>('input:not([type])')[2]!
  end.value = '#abcdef'
  end.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  fetch.mockResolvedValueOnce(result({}, 409))
  click(root, 'Применить')
  await flush()
  const fresh = brand('Fresh', '#aabbcc', 9)
  Object.assign(fresh.payload, { accentColorEnd: '#ddeeff' })
  fetch.mockResolvedValueOnce(result(fresh))
  click(root, 'Получить новую версию для применения черновика')
  await flush()
  pauseAppearance()
  unmountApp()
  root.remove()
  restoreActor('1')
  fetch.mockResolvedValueOnce(verified())
  fetch.mockResolvedValueOnce(result(fresh))
  const restored = await mount()
  fetch.mockResolvedValueOnce(result(brand('Fresh', '#123456', 10)))
  click(restored, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toMatchObject({
    version: 9,
    name: 'Fresh',
    accentColor: '#123456',
    accentColorEnd: '#abcdef',
  })
})

it('retains a temporarily empty gradient field for correction and serializes Solid as an empty endpoint', async () => {
  const root = await mount()
  const mode = root.querySelector('select')!
  mode.value = 'gradient'
  mode.dispatchEvent(new Event('change', { bubbles: true }))
  await flush()
  const end = root.querySelectorAll<HTMLInputElement>('input:not([type])')[2]!
  end.value = ''
  end.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
  expect(mode.value).toBe('gradient')
  expect(root.querySelectorAll('[data-picker^="accent-"] input[type=color]')).toHaveLength(2)
  click(root, 'Применить')
  await flush()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(root.querySelector('[role=alert]')!.textContent).toContain('#RRGGBB')
  mode.value = 'solid'
  mode.dispatchEvent(new Event('change', { bubbles: true }))
  await flush()
  expect(root.querySelectorAll('[data-picker^="accent-"] input[type=color]')).toHaveLength(1)
  fetch.mockResolvedValueOnce(result(brand('Live', '#2563eb', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls[1]![1].body)).toMatchObject({
    accentColor: '#2563eb',
    accentColorEnd: '',
  })
})

it('publishes complete per-mode groups only after Apply, keeps the other link mode and reports a conflict', async () => {
  const root = await mount()
  const link = root.querySelector<HTMLInputElement>('[data-part="link-color"]')!
  link.value = '#314780'
  link.dispatchEvent(new Event('input'))
  const mode = root.querySelector<HTMLSelectElement>('[data-part="canvas-mode"]')!
  mode.value = 'solid'
  mode.dispatchEvent(new Event('change'))
  await flush()
  const panels = root.querySelectorAll<HTMLElement>('[data-part="branding-preview"] > div')
  expect(panels[0]!.style.getPropertyValue('--goadmin-brand-link-color')).toBe('#314780')
  expect(panels[1]!.style.getPropertyValue('--goadmin-brand-link-color')).toBe('initial')
  expect(document.documentElement.style.getPropertyValue('--goadmin-brand-link-color')).toBe('')
  fetch.mockResolvedValueOnce(result({}, 409))
  fetch.mockResolvedValueOnce(
    result({
      ...brand('Other', '#334455', 3),
      payload: { name: 'Other', linkColor: { light: '#809090', dark: '#aabbcc' } },
    }),
  )
  click(root, 'Применить')
  await flush()
  expect(root.textContent).toContain('Сохранённые настройки')
  expect(link.value).toBe('#314780')
  expect(JSON.parse(fetch.mock.calls[1]![1].body)).toMatchObject({
    linkColor: { light: '#314780', dark: '' },
    canvasBackground: {
      light: { mode: 'solid', colorEnd: '' },
      dark: { mode: 'inherit', color: '', colorEnd: '' },
    },
  })
})

it('previews a paired scheme, edits one theme and publishes the palette ID and branding fields', async () => {
  const root = await mount()
  const rootAccent = document.documentElement.style.getPropertyValue('--color-primary')
  input(root, 0, 'Keep name')
  click(root, 'Emerald')
  await flush()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(document.documentElement.style.getPropertyValue('--color-primary')).toBe(rootAccent)
  expect(root.textContent).toContain('Сравнить с сохранёнными цветами')
  expect(root.querySelector<HTMLInputElement>('[data-part="link-color"]')!.value).toBe('#14543F')

  const dark = [...root.querySelectorAll<HTMLElement>('[role=tab]')].find(
    (el) => el.textContent === 'Тёмная',
  )!
  dark.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
  dark.focus()
  dark.click()
  await flush()
  const link = root.querySelector<HTMLInputElement>('[data-part="link-color"]')!
  expect(link.value).toBe('#A4E4C7')
  click(root, 'Наследовать цвет ссылок этой темы')
  await flush()
  expect(link.value).toBe('')
  fetch.mockResolvedValueOnce(result(brand('Keep name', '#137358', 2)))
  click(root, 'Применить')
  await flush()
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).toEqual({
    reset: false,
    version: 1,
    name: 'Keep name',
    paletteId: 'emerald',
    accentColor: '#137358',
    accentColorEnd: '',
    linkColor: { light: '#14543F', dark: '' },
    canvasBackground: {
      light: { mode: 'solid', color: '#F0F8F4', colorEnd: '' },
      dark: { mode: 'solid', color: '#172B26', colorEnd: '' },
    },
  })
})

it('undoes a scheme back to the exact unfinished draft and leaves the isolated product dialog read-only', async () => {
  const root = await mount()
  input(root, 1, '#12')
  click(root, 'Violet')
  await flush()
  click(root, 'Вернуть цвета до выбора схемы')
  await flush()
  expect(root.querySelector<HTMLInputElement>('[data-part="accent-color"]')!.value).toBe('#12')
  click(root, 'Открыть карточку')
  await flush()
  const dialog = document.querySelector('[role=dialog]')!
  expect(dialog.textContent).toContain('Настольная лампа')
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('keeps recent colors locally and only remembers valid complete values', async () => {
  localStorage.clear()
  const root = await mount()
  const link = root.querySelector<HTMLInputElement>('[data-part="link-color"]')!
  for (const hex of ['#123', '#adcded']) {
    link.value = hex
    link.dispatchEvent(new Event('input'))
    link.dispatchEvent(new Event('change'))
  }
  await flush()
  expect(JSON.parse(localStorage.getItem('goadmin.color-history.1')!)).toEqual(['#ADCDED'])
  expect(fetch).toHaveBeenCalledTimes(1)
  localStorage.clear()
})
