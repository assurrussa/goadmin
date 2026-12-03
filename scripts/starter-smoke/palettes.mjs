import assert from 'node:assert/strict'
import { dialogCloseContrast, rolePermissionContrast } from './palette-interaction-contrast.mjs'

const roles = [
  '--goadmin-canvas-bg', '--color-background', '--color-surface', '--color-card',
  '--color-popover', '--color-input', '--color-muted-foreground', '--color-border', '--color-overlay',
  '--goadmin-palette-control-bg', '--goadmin-palette-table-bg',
]

function colors(target) {
  return target.evaluate((element, names) => {
    const probe = document.createElement('span')
    element.append(probe)
    try {
      return Object.fromEntries(names.map(name => {
        probe.style.color = `var(${name})`
        return [name, getComputedStyle(probe).color]
      }))
    } finally { probe.remove() }
  }, roles)
}

const preview = (page, mode) => page.locator(`[data-brand-preview-mode="${mode}"]`)

async function nativeControlContrast(page, description) {
  const panel = page.locator('[aria-labelledby="branding-title"]')
  const ratios = await panel.locator('.appearance-select:visible').evaluateAll(controls => {
    const luminance = value => value.match(/[\d.]+/g).slice(0, 3)
      .map(channel => Number(channel) / 255)
      .map(channel => channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4)
      .reduce((sum, channel, index) => sum + channel * [.2126, .7152, .0722][index], 0)
    const panel = controls[0].closest('section')
    const surface = luminance(getComputedStyle(panel).backgroundColor)
    return controls.map(control => {
      const border = luminance(getComputedStyle(control).borderTopColor)
      return (Math.max(border, surface) + .05) / (Math.min(border, surface) + .05)
    })
  })
  assert.ok(ratios.length > 0 && ratios.every(ratio => ratio >= 3), `${description}: native control boundary ${ratios}`)
}


async function floatingPaint(page, expect, panel, overrides) {
  const expected = await colors(panel)
  const settle = async (target, trigger) => {
    await expect(target).toBeVisible()
    assert.deepEqual(await colors(target), expected)
    const bounds = await target.boundingBox()
    const viewport = page.viewportSize()
    assert.ok(bounds && viewport && bounds.x >= 0 && bounds.y >= 0 &&
      bounds.x + bounds.width <= viewport.width + 1 && bounds.y + bounds.height <= viewport.height + 1,
    'Floating preview stays inside the viewport')
    await page.keyboard.press('Escape')
    await expect(target).toHaveCount(0)
    await expect(trigger).toBeFocused()
  }

  const dialogTrigger = panel.getByRole('button', { name: /^(View product|Открыть карточку)$/ })
  await dialogTrigger.click()
  const dialog = page.getByRole('dialog')
  const overlay = page.locator('[data-ui="dialog"][data-part="overlay"]')
  await expect(overlay).toHaveCSS('background-color', overrides?.overlay ?? expected['--color-overlay'])
  await expect(dialog).toBeVisible()
  if (overrides) {
    await expect(dialog).toHaveCSS('background-color', overrides.dialog ?? expected['--color-card'])
  }
  const tabCount = await dialog.getByRole('button').count()
  for (let i = 0; i <= tabCount; i++) {
    await page.keyboard.press('Tab')
    assert.ok(await dialog.evaluate(node => node.contains(document.activeElement)), 'Modal preview keeps keyboard focus')
  }
  await settle(dialog, dialogTrigger)

  const selectTrigger = panel.getByRole('combobox', { name: /^(Status|Статус)$/ })
  await selectTrigger.click()
  const select = page.getByRole('listbox')
  if (overrides) {
    await expect(select).toHaveCSS('background-color', overrides.select ?? expected['--color-popover'])
  }
  await settle(select, selectTrigger)

  const menuTrigger = panel.getByRole('button', { name: /^(Actions|Действия)$/ })
  await menuTrigger.click()
  const menu = page.locator('[data-ui="dropdown-menu"][data-part="content"]')
  const submenu = page.locator('[data-ui="dropdown-menu"][data-part="sub-content"]')
  await expect(menu).toBeVisible()
  if (overrides) {
    await expect(menu).toHaveCSS('background-color', overrides.menu ?? expected['--color-popover'])
  }
  const submenuTrigger = menu.getByRole('menuitem', { name: /^(Status|Статус)$/ })
  await submenuTrigger.focus()
  await page.keyboard.press('ArrowRight')
  await expect(submenu).toBeVisible()
  if (overrides) {
    await expect(submenu).toHaveCSS('background-color', overrides.submenu ?? expected['--color-popover'])
  }
  assert.deepEqual(await colors(submenu), expected)
  await page.keyboard.press('ArrowLeft')
  await expect(submenu).toHaveCount(0)
  await expect(submenuTrigger).toBeFocused()
  await settle(menu, menuTrigger)
}

async function componentOverridePaint(page, expect, brandingURL, setTheme) {
  const pack = await page.locator('html').getAttribute('data-admin-theme')
  assert.ok(pack)
  const tab = await page.context().newPage()
  try {
    await tab.addInitScript(pack => {
      if (window.top !== window) return
      const theme = `html[data-admin-theme=${CSS.escape(pack)}]`
      const dark = `${theme}[data-theme-mode="dark"]`
      const light = `${theme}[data-theme-mode="light"]`
      const sheet = new CSSStyleSheet()
      sheet.replaceSync(`
        ${light} { --goadmin-dialog-bg: #49284e; }
        ${light} [data-ui="dialog"][data-part="content"] { --goadmin-dialog-bg: initial; }
        ${dark} [data-ui="dialog"][data-part="content"] { --goadmin-dialog-bg: #345678 !important; }
        ${dark} [data-ui="dialog"][data-part="overlay"] { --goadmin-dialog-overlay: #1e2e3e; }
        ${dark} [data-ui="select"][data-part="content"] { --goadmin-menu-bg: #25435f; }
        ${dark} [data-ui="dropdown-menu"][data-part="content"] { --goadmin-menu-bg: #243955; }
        ${dark} [data-ui="dropdown-menu"][data-part="sub-content"] { --goadmin-menu-bg: #335372; }
      `)
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
    }, pack)
    const dark = {
      dialog: 'rgb(52, 86, 120)', overlay: 'rgb(30, 46, 62)',
      select: 'rgb(37, 67, 95)', menu: 'rgb(36, 57, 85)', submenu: 'rgb(51, 83, 114)',
    }
    await tab.goto(brandingURL)
    for (const mode of ['light', 'dark']) {
      await setTheme(mode)
      await tab.reload()
      await expect(tab.locator('html')).toHaveAttribute('data-theme-mode', mode)
      if (mode === 'dark') {
        await tab.locator('[data-quick-navigation-trigger]').click()
        await expect(tab.getByRole('dialog')).toHaveCSS('background-color', dark.dialog)
        await tab.keyboard.press('Escape')
        await expect(tab.getByRole('dialog')).toHaveCount(0)
      }
      const opposite = mode === 'dark' ? 'light' : 'dark'
      await floatingPaint(tab, expect, preview(tab, opposite), mode === 'light' ? dark : {})
    }
  } finally {
    await tab.close()
  }
}

export async function fullPaletteAcceptance({ page, expect, get, send }) {
  const original = await get('/auth/profile/appearance')
  const brandingURL = '/auth/profile/settings#branding'
  const matrix = []
  const setTheme = async theme => {
    const current = await get('/auth/profile/appearance')
    if (current.payload.theme === theme) return
    const response = await send('PATCH', '/auth/profile/appearance', {
      version: current.version, payload: { ...current.payload, theme },
    })
    assert.equal(response.status(), 200)
  }
  try {
    for (const name of ['Ocean', 'Graphite', 'Emerald', 'Violet', 'Mono']) {
      await page.goto(brandingURL)
      const select = page.getByRole('button', { name, exact: true })
      await select.click()
      await expect(select).toHaveAttribute('aria-pressed', 'true')
      const samples = Object.fromEntries(await Promise.all(['light', 'dark'].map(async mode =>
        [mode, await colors(preview(page, mode))])))
      for (const mode of ['light', 'dark']) {
        assert.notEqual(samples[mode]['--color-card'], samples[mode]['--color-background'])
        assert.notEqual(samples[mode]['--color-muted-foreground'], samples[mode]['--color-card'])
      }
      const [applied] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'PUT'),
        page.getByRole('button', { name: /^(Apply|Применить)$/, exact: true }).click(),
      ])
      assert.equal(applied.status(), 200)
      assert.equal((await applied.json()).payload.paletteId, name.toLowerCase())
      for (const mode of ['light', 'dark']) {
        await setTheme(mode)
        await page.reload()
        await expect(page.locator('html')).toHaveAttribute('data-theme-mode', mode)
        await expect(select).toHaveAttribute('aria-pressed', 'true')
        const live = await colors(page.locator('html'))
        assert.deepEqual(live, samples[mode], `${name}/${mode}: preview/apply/reload paint`)
        await nativeControlContrast(page, `${name}/${mode}`)
        const themeOfPreview = mode === 'dark' ? 'light' : 'dark'
        if (name === 'Ocean' && mode === 'dark') {
          await dialogCloseContrast(page, expect, preview(page, 'light'))
        }
        if ((name === 'Ocean' && mode === 'light') || (name === 'Emerald' && mode === 'dark')) {
          await rolePermissionContrast(page, expect)
          await page.goto(brandingURL)
        }
        if (name === 'Graphite') {
          await floatingPaint(page, expect, preview(page, themeOfPreview))
          await page.goto('/products')
          const header = page.locator('[data-ui="datagrid"][data-part="table"] thead')
          await expect(header).toHaveCSS('background-color', samples[mode]['--goadmin-palette-table-bg'])
          const sticky = header.locator('th.sticky')
          assert.ok(await sticky.count() > 0, 'Products table uses sticky headers')
          for (const cell of await sticky.all()) {
            await expect(cell).toHaveCSS('background-color', samples[mode]['--goadmin-palette-table-bg'])
          }
          await page.goto(brandingURL)
        }
        matrix.push({ name, mode, live })
      }
    }
    await componentOverridePaint(page, expect, brandingURL, setTheme)
  } finally {
    const current = await get('/auth/branding')
    const reset = await send('PUT', '/auth/branding', { version: current.version, reset: true })
    assert.equal(reset.status(), 200)
    assert.equal((await reset.json()).payload.paletteId, '')
    await setTheme(original.payload.theme)
    await page.goto('/auth/profile/settings#interface')
  }
  return matrix
}
