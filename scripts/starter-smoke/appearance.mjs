import assert from 'node:assert/strict'
import { selectTheme, assertSystemTheme, selectSettingsSection, assertSettingsNavigation, assertBrandingLayout } from './appearance-controls.mjs'
import path from 'node:path'
import { appearanceGeometry, appearanceVisualAcceptance } from './appearance-visual.mjs'
import { fullPaletteAcceptance } from './palettes.mjs'

// Keep the deliberate HTTP failure in its own page and validate every network,
// console and page error there. The main acceptance page still requires zero errors.
async function unfinishedGradientConflict({ context, config, expect, send, branding, brandTitle }) {
  const page = await context.newPage()
  const pageErrors = [], consoleErrors = [], failedResponses = []
  page.on('pageerror', error => pageErrors.push(error.message))
  page.on('console', message => { if (message.type() === 'error') consoleErrors.push({ text: message.text(), url: message.location().url }) })
  page.on('response', response => {
    if (response.status() >= 400) failedResponses.push({ url: response.url(), method: response.request().method(), status: response.status() })
  })
  try {
    await page.goto('/auth/profile/settings#branding')
    const end = page.getByLabel('Конечный цвет градиента', { exact: true })
    await expect(end).toHaveValue('#FEFEFE')
    assert.equal((await send('PUT', '/auth/branding', {
      version: branding.version, name: brandTitle,
      accentColor: branding.payload.accentColor, accentColorEnd: branding.payload.accentColorEnd,
    })).status(), 200)
    const apply = page.getByRole('button', { name: 'Применить', exact: true })
    await end.fill('#123456')
    const conflictResponse = page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'PUT')
    await apply.click()
    assert.equal((await conflictResponse).status(), 409)
    await end.fill('')
    const freshResponse = page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'GET')
    await page.getByRole('button', { name: 'Получить новую версию для применения черновика', exact: true }).click()
    assert.equal((await freshResponse).status(), 200)
    await expect(apply).toBeEnabled()
    await expect(page.getByLabel('Тип акцента', { exact: true })).toHaveValue('gradient')
    await expect(end).toHaveValue('')
    await apply.click()
    await expect(page.getByText('Укажите HEX-цвет в формате #RRGGBB.', { exact: true })).toBeVisible()
    await end.fill('#fefefe')
    const correctedResponse = page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'PUT')
    await apply.click()
    const corrected = await correctedResponse
    assert.equal(corrected.status(), 200)
    await corrected.finished()
    await expect(apply).toBeEnabled()
    const url = new URL('/auth/branding', config.url).href
    assert.deepEqual(failedResponses, [{ url, method: 'PUT', status: 409 }])
    assert.deepEqual(pageErrors, [])
    assert.ok(consoleErrors.length <= 1)
    for (const error of consoleErrors) {
      assert.equal(error.url, url)
      assert.equal(error.text, 'Failed to load resource: the server responded with a status of 409 (Conflict)')
    }
    return { preserved: true, expectedHTTPConflicts: 1, expectedConsoleMessages: consoleErrors.length }
  } finally { await page.close() }
}

export async function appearanceAcceptance({ page, context, browser, config, credentials, folder, name, expect, login, logout, result }) {
  await page.setViewportSize({ width: 1440, height: 1000 })
  const get = async url => {
    const response = await context.request.get(url)
    assert.equal(response.status(), 200, url)
    return response.json()
  }
  const send = async (method, url, data, csrf = true, origin = config.url) => {
    const token = (await context.cookies(config.url)).find(cookie => cookie.name === 'csrf_token')?.value
    return context.request.fetch(url, { method, data, maxRedirects: 0,
      headers: { Accept: 'application/json', Origin: origin, Referer: `${config.url}/auth/profile/settings`,
        ...(csrf ? { 'X-CSRF-Token': token } : {}) } })
  }
  // Establish a known baseline on owned reruns that previously stopped after Apply.
  const previousBrand = await get('/auth/branding')
  if (Object.values(previousBrand.payload).some(Boolean)) {
    assert.equal((await send('PUT', '/auth/branding', { version: previousBrand.version, reset: true })).status(), 200)
  }
  await page.goto('/auth/profile/settings#interface')
  await expect(page.getByRole('heading', { name: /^(Settings|Настройки)$/, exact: true })).toBeVisible()
  const set = async (label, value) => {
    const select = page.locator('section[aria-labelledby="appearance-title"]').getByLabel(label, { exact: true })
    const settled = () => expect(page.locator('section[aria-labelledby="appearance-title"]').getByRole('status')).toHaveText(/^(Saved|Сохранено)$/)
    if (await select.inputValue() === value) {
      await settled()
      return get('/auth/profile/appearance')
    }
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/auth/profile/appearance' && r.request().method() === 'PATCH'),
      select.selectOption(value),
    ])
    assert.equal(response.status(), 200)
    const document = await response.json()
    await settled()
    return document
  }
  // Inertia Back restores cached page props. A newer successful header save must
  // retain its version and paint when returning to the older settings page.
  await assertSettingsNavigation(page, expect)
  await set(/^(Theme|Тема)$/, 'system')
  await selectTheme(page, expect, 'system')
  await assertSystemTheme(page, expect)
  await set(/^(Theme|Тема)$/, 'light')
  await page.locator('[data-profile-menu-trigger]').click()
  await page.locator('[role="menu"] a[href="/auth/profile"]').click()
  await expect(page).toHaveURL(/\/auth\/profile$/)
  const [headerSave] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/auth/profile/appearance' && r.request().method() === 'PATCH'),
    selectTheme(page, expect, 'dark'),
  ])
  assert.equal(headerSave.status(), 200)
  const headerVersion = (await headerSave.json()).version
  await page.goBack()
  await expect(page).toHaveURL(/\/auth\/profile\/settings/)
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark')
  await expect(page.locator('#appearance-theme')).toHaveValue('dark')
  const currentDensity = await page.locator('#appearance-density').inputValue()
  const densityChange = await set(/^(Density|Плотность)$/, currentDensity === 'comfortable' ? 'default' : 'comfortable')
  assert.equal(densityChange.version, headerVersion + 1, 'Back must preserve the newest CAS version')
  await set(/^(Density|Плотность)$/, 'compact')
  await set(/^(Language|Язык)$/, 'en')
  await page.goto('/users')
  const cells = page.locator('[data-ui="table"][data-part="cell"]')
  await expect(cells.first()).toBeVisible()
  const tableMeasurement = async density => {
    let measured
    await expect.poll(async () => {
      measured = await cells.first().evaluate(async n => {
        await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
        const before = n.getBoundingClientRect().height
        await new Promise(resolve => requestAnimationFrame(resolve))
        const height = n.getBoundingClientRect().height
        return { height, stable: n.isConnected && height > 0 && Math.abs(before - height) < .1,
          row: n.parentElement?.querySelector('[role="checkbox"]')?.getAttribute('aria-label'),
          padding: getComputedStyle(n).paddingTop, density: document.documentElement.dataset.density,
          viewport: innerWidth, locale: document.documentElement.lang }
      })
      return measured.stable && measured.density === density && measured.viewport === 1440 &&
        measured.locale === 'en' && measured.padding === (density === 'compact' ? '6px' : '20px')
    }, { message: `Wait for a stable visible ${density} data row` }).toBe(true)
    assert.ok(measured.row, 'Measure an actual record row with a selection identity')
    return measured
  }
  const compact = await tableMeasurement('compact')
  const compactRowHeight = compact.height
  await page.goto('/auth/profile/settings#interface')
  await set(/^(Language|Язык)$/, 'ru')
  const saved = await get('/auth/profile/appearance')
  assert.deepEqual(saved.payload, { schemaVersion: 1, theme: 'dark', locale: 'ru', density: 'compact' })
  await logout(page)
  await login(page, credentials.email, credentials.password)
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark')
  await expect(page.locator('html')).toHaveAttribute('data-density', 'compact')

  // A distinct browser has no localStorage or cookies from this account.
  const other = await browser.newContext({ baseURL: config.url, viewport: { width: 1440, height: 1000 }, colorScheme: 'light' })
  try {
    const fresh = await other.newPage()
    await login(fresh, credentials.email, credentials.password)
    await expect(fresh.locator('html')).toHaveAttribute('data-theme-mode', 'dark')
    await expect(fresh.locator('html')).toHaveAttribute('lang', 'ru')
    await expect(fresh.locator('html')).toHaveAttribute('data-density', 'compact')
  } finally { await other.close() }

  await selectSettingsSection(page, expect, 'branding')
  await assertBrandingLayout(page, expect)
  const brandTitle = 'M'.repeat(80)
  await page.getByLabel('Название админки', { exact: true }).fill(brandTitle)
  const baselineAccent = (await appearanceGeometry(page)).accent
  const publishedCanvasImage = await page.locator('[data-ui="admin-shell"]').evaluate(shell => getComputedStyle(shell).backgroundImage)
  const schemeContrast = []
  const brandingEditor = page.locator('[aria-labelledby="branding-title"]')
  for (const scheme of ['Ocean', 'Graphite', 'Emerald', 'Violet', 'Mono']) {
    await brandingEditor.getByRole('button', { name: scheme, exact: true }).click()
    const { panels } = await appearanceGeometry(page)
    assert.equal(panels.length, 2)
    for (const panel of panels) {
      assert.equal(panel.statuses.length, 2)
      for (const item of [panel.link, panel.button, panel.field, panel.selectedRow, ...panel.statuses])
        assert.ok(item.contrast >= 4.5, `${name}/${scheme}/${panel.dark}: text contrast ${item.contrast}`)
      assert.ok(panel.focus.contrast >= 3, `${name}/${scheme}/${panel.dark}: focus contrast ${panel.focus.contrast}`)
    }
    schemeContrast.push({ scheme, panels })
    await brandingEditor.getByRole('button', { name: 'Вернуть цвета до выбора схемы' }).click()
  }
  await page.getByLabel('Тип акцента', { exact: true }).selectOption('solid')
  let customPreviews
  const customContrast = []
  for (const accent of ['#ffffff', '#000000', '#7c3aed']) {
    await page.getByLabel('Акцентный цвет', { exact: true }).fill(accent)
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    const geometry = await appearanceGeometry(page)
    assert.deepEqual(geometry.accent, baselineAccent, 'Draft accent must not change the published root palette')
    assert.equal(geometry.panels.length, 2)
    assert.deepEqual(geometry.panels.map(panel => panel.dark).sort(), [false, true])
    for (const panel of geometry.panels) for (const part of ['link', 'button', 'field']) {
      assert.ok(panel[part].contrast >= 4.5, `${accent}/${panel.dark}/${part}: actual custom preview contrast ${panel[part].contrast}`)
    }
    customPreviews = geometry.panels
    customContrast.push({ accent, panels: geometry.panels })
  }
  await expect(page.locator('[data-picker^="accent-"] input[type="color"]')).toHaveCount(1)
  await expect(page.getByLabel('Конечный цвет градиента', { exact: true })).toHaveCount(0)
  await page.getByLabel('Тип акцента', { exact: true }).selectOption('gradient')
  await expect(page.locator('[data-picker^="accent-"] input[type="color"]')).toHaveCount(2)
  await page.getByLabel('Конечный цвет градиента', { exact: true }).fill('#fefefe')
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  const gradientPreview = await appearanceGeometry(page)
  assert.deepEqual(gradientPreview.accent, baselineAccent, 'Gradient preview must remain isolated')
  for (const panel of gradientPreview.panels) {
    assert.ok(panel.button.image.includes('linear-gradient(135deg'), 'Preview must render a fixed-angle gradient')
    assert.equal(panel.button.samples, 101)
    assert.ok(panel.button.contrast >= 4.5, 'Every sampled point of the actual gradient must meet AA')
  }
  customPreviews = gradientPreview.panels
  const modeEditor = page.getByRole('tablist', { name: 'Редактируемая тема' })
  const linkEditor = page.locator('[data-part="link-color"]')
  const backgroundEditor = page.locator('[data-part="canvas-mode"]')
  await modeEditor.getByRole('tab', { name: 'Светлая' }).click()
  await linkEditor.fill('#294468')
  await modeEditor.getByRole('tab', { name: 'Тёмная' }).click()
  await linkEditor.fill('#B8D3FA')
  await backgroundEditor.selectOption('gradient')
  await page.getByLabel('Начальный цвет фона', { exact: true }).fill('#161B24')
  await page.getByLabel('Конечный цвет фона', { exact: true }).fill('#233246')
  const darkPreview = page.locator('[data-part="branding-preview"] > .dark')
  await expect(darkPreview.locator('a')).toHaveCSS('color', 'rgb(184, 211, 250)')
  await expect(page.locator('[data-part="branding-preview"] > :not(.dark) a')).toHaveCSS('color', 'rgb(41, 68, 104)')
  await expect(darkPreview).toHaveCSS('background-image', /linear-gradient/)
  await expect(page.locator('[data-ui="admin-shell"]')).toHaveCSS('background-image', publishedCanvasImage)
  const png = Buffer.from(await page.evaluate(() => {
    const canvas = document.createElement('canvas'); canvas.width = 64; canvas.height = 32
    const c = canvas.getContext('2d'); c.fillStyle = '#7c3aed'; c.fillRect(0, 0, 64, 32)
    return Array.from(Uint8Array.from(atob(canvas.toDataURL('image/png').split(',')[1]), c => c.charCodeAt(0)))
  }))
  for (const label of ['Логотип для светлой темы', 'Логотип для тёмной темы']) {
    await page.getByLabel(label, { exact: true }).setInputFiles({ name: 'brand.png', mimeType: 'image/png', buffer: png })
  }
  const apply = page.getByRole('button', { name: 'Применить', exact: true })
  await expect(apply).toBeEnabled()
  const [published] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'PUT'), apply.click(),
  ])
  assert.equal(published.status(), 200)
  const expectedAccent = dark => customPreviews.find(panel => panel.dark === dark).link.foreground.map(Math.round)
  await expect.poll(async () => (await appearanceGeometry(page)).accent).toEqual(expectedAccent(true))
  assert.notDeepEqual(expectedAccent(true), baselineAccent, 'Successful Apply must change the live palette')
  const branding = await get('/auth/branding')
  assert.equal(branding.payload.name, brandTitle)
  assert.equal(branding.payload.accentColor, '#7C3AED')
  assert.equal(branding.payload.accentColorEnd, '#FEFEFE')
  assert.deepEqual(branding.payload.linkColor, { light: '#294468', dark: '#B8D3FA' })
  assert.deepEqual(branding.payload.canvasBackground.dark, {mode:'gradient', color:'#161B24', colorEnd:'#233246'})
  await expect(page.locator('[data-ui="admin-shell"]')).toHaveCSS('background-image', /linear-gradient/)
  await expect(page.locator('[data-ui="admin-shell"]')).toHaveCSS('background-color', 'rgb(22, 27, 36)')
  const gradientConflict = await unfinishedGradientConflict({ context, config, expect, send, branding, brandTitle })
  assert.ok(await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--goadmin-primary-image').includes('linear-gradient(135deg')), 'Apply must publish gradient fill tokens')
  await page.locator('[data-profile-menu-trigger]').click()
  await page.locator('[role="menu"] a[href="/auth/profile"]').click()
  await expect(page).toHaveURL(/\/auth\/profile$/)
  await page.goBack()
  await expect(page).toHaveURL(/\/auth\/profile\/settings#branding$/)
  await expect(page.locator('[data-ui="admin-brand"]').filter({ visible: true }).first()).toContainText(brandTitle)
  await page.setViewportSize({ width: 390, height: 844 })
  await assertSettingsNavigation(page, expect)
  await assertBrandingLayout(page, expect)
  await selectSettingsSection(page, expect, 'interface')
  await selectSettingsSection(page, expect, 'branding')
  await expect(page.getByLabel('Название админки', { exact: true })).toHaveValue(brandTitle)
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), '80 unbroken brand characters must reflow on mobile')
  await page.screenshot({ path: path.join(folder, `${name}-branding-long-mobile.png`), fullPage: true })
  await page.setViewportSize({ width: 1440, height: 1000 })
  const anonymous = await browser.newContext({ baseURL: config.url })
  try {
    for (const variant of ['light', 'dark']) {
      const asset = await anonymous.request.get(`/public/branding/${variant}`)
      assert.equal(asset.status(), 200)
      assert.match(asset.headers()['content-type'], /image\/png/)
      const etag = asset.headers().etag; assert.ok(etag)
      assert.equal((await anonymous.request.get(`/public/branding/${variant}`, { headers: { 'If-None-Match': etag } })).status(), 304)
    }
    assert.equal((await anonymous.request.get('/public/branding/other')).status(), 404)
    const loginPage = await anonymous.newPage()
    await loginPage.goto('/auth/login')
    await expect(loginPage.getByText(brandTitle, { exact: true }).filter({ visible: true }).first()).toBeVisible()
  } finally { await anonymous.close() }
  await page.screenshot({ path: path.join(folder, `${name}-appearance-brand-dark-ru.png`), fullPage: true })

  // Actual native middleware rejects both requests before persistence.
  for (const csrf of [false, true]) {
    for (const [method, url, data] of [
      ['PATCH', '/auth/profile/appearance', { version: saved.version, payload: saved.payload }],
      ['PUT', '/auth/branding', { version: branding.version, name: 'MUST NOT SAVE', accentColor: '' }],
    ]) {
      const denied = await send(method, url, data, csrf, csrf ? 'https://foreign.example.test' : config.url)
      assert.equal(denied.status(), 419)
      assert.match(denied.headers()['content-type'], /application\/json/)
      assert.equal(denied.headers().location, undefined)
    }
  }
  assert.equal((await get('/auth/branding')).payload.name, brandTitle)
  assert.deepEqual(await get('/auth/profile/appearance'), saved)
  const forged = await send('PATCH', '/auth/profile/appearance', { version: saved.version, payload: saved.payload, owner: '999999' })
  assert.equal(forged.status(), 400)
  assert.equal((await send('PATCH', '/auth/profile/appearance', { version: saved.version - 1, payload: saved.payload })).status(), 409)
  assert.equal((await send('PUT', '/auth/branding', { version: branding.version - 1, name: 'CONFLICT', accentColor: '' })).status(), 409)
  const roles = await get('/roles/data?limit=100')
  const superRole = roles.data.find(r => r.item.slug === 'super_admin')
  assert.equal((await send('POST', '/auth/role-preview', { roleId: Number(superRole.selectionId) })).status(), 200)
  try {
    assert.equal((await send('PATCH', '/auth/profile/appearance', { version: saved.version, payload: saved.payload })).status(), 403)
    assert.equal((await send('PUT', '/auth/branding', { version: branding.version, reset: true })).status(), 403)
  } finally { assert.equal((await send('POST', '/auth/role-preview', { roleId: 0 })).status(), 200) }
  await logout(page)
  await login(page, credentials.restrictedEmail, credentials.password)
  await page.goto('/auth/profile/settings#interface')
  await assertSettingsNavigation(page, expect, { branding: false })
  assert.equal((await context.request.get('/auth/branding')).status(), 403)
  const restricted = await get('/auth/profile/appearance')
  assert.notEqual(restricted.owner, saved.owner)
  assert.equal(restricted.version, 0)
  await logout(page)
  await login(page, credentials.email, credentials.password)

  await page.goto('/auth/profile/settings#interface')
  await set('Тема', 'light')
  await expect.poll(async () => (await appearanceGeometry(page)).accent).toEqual(expectedAccent(false))
  await set('Плотность', 'comfortable')
  await set('Язык', 'en')
  await page.setViewportSize({ width: 390, height: 844 })
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  await page.screenshot({ path: path.join(folder, `${name}-appearance-comfortable-mobile-en.png`), fullPage: true })
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.goto('/users')
  await expect(cells.first()).toBeVisible()
  const comfortable = await tableMeasurement('comfortable')
  const comfortableRowHeight = comfortable.height
  assert.equal(comfortable.row, compact.row, 'Compare the same record in both densities')
  assert.ok(comfortableRowHeight > compactRowHeight, `comfortable table rows must be larger than compact rows: ${JSON.stringify({ compact, comfortable })}`)
  await page.goto('/auth/profile/settings#interface')
  await set(/^(Density|Плотность)$/, 'default')
  await selectSettingsSection(page, expect, 'branding', { keyboard: true })
  const resetButton = page.getByRole('button', { name: 'Reset branding', exact: true })
  await expect(resetButton).toBeEnabled()
  await resetButton.focus(); await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('all users')
  assert.ok(await dialog.evaluate(n => n.contains(document.activeElement)))
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(resetButton).toBeFocused()
  assert.equal((await get('/auth/branding')).payload.name, brandTitle, 'cancel reset must retain published brand')
  await resetButton.focus(); await page.keyboard.press('Enter')
  const confirmation = dialog.getByRole('button', { name: 'Confirm reset', exact: true })
  await confirmation.focus()
  const [reset] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/auth/branding' && r.request().method() === 'PUT'),
    page.keyboard.press('Enter'),
  ])
  assert.equal(reset.status(), 200)
  const resetBrand = await get('/auth/branding')
  assert.equal(resetBrand.payload.name, '')
  assert.equal(resetBrand.payload.accentColorEnd, '')
  assert.deepEqual(resetBrand.payload.linkColor, { light: '', dark: '' })
  assert.deepEqual(resetBrand.payload.canvasBackground, {
    light: { mode: 'inherit', color: '', colorEnd: '' },
    dark: { mode: 'inherit', color: '', colorEnd: '' },
  })
  const fullPalettes = await fullPaletteAcceptance({ page, expect, get, send })
  await appearanceVisualAcceptance({ browser, context, page, config, folder, name, expect, result, get, send })
  result.appearance = { crossBrowser: true, relogin: true, autosave: true, ownerIsolation: true,
    history: { appearance: true, branding: true }, longBrandMobile: true,
    settingsNavigation: { desktopGroups: true, mobileSelect: true, brandingPermission: true },
    themeButton: { threeModeCycle: true, liveSystemAndReload: true },
    branding: { published: true, publicPNG: true, etag: true, reset: true, resetCancelAndKeyboard: true, unfinishedGradientConflict: gradientConflict,
      schemeContrast, fullPalettes, customContrast, appliedLightAndDark: true },
    densityGeometry: { compactRowHeight, comfortableRowHeight },
    browserZoom200Percent: true, nativeCSRF: true, nativeRBAC: true, preview: true }
}

