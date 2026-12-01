import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { randomBytes, randomUUID } from 'node:crypto'
import { cpSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { firefox, expect } from 'playwright/test'
import { connectProductEventsMCP as connectStdio } from './mcp-client.mjs'
import { draftProductMCP } from './draft-product-mcp.mjs'
import { permissionCheckbox } from './role-editor.mjs'

// product-unpublish.py owns this fresh database, app, port and cleanup.
const { ADMIN_URL: origin, UNPUBLISH_QA_PROJECT: project, UNPUBLISH_QA_CLI: binary } = process.env
assert.match(project, /^goadmin-unpublish-[a-f0-9]{12}$/)
const compose = (...args) =>
  execFileSync(
    'docker',
    ['compose', '-p', project, '-f', process.env.UNPUBLISH_QA_COMPOSE || 'compose.yaml', ...args],
    {
      encoding: 'utf8',
      timeout: 120000,
    },
  ).trim()
const sql = (stmt) =>
  compose(
    'exec',
    '-T',
    'postgres',
    'psql',
    '-XAtq',
    '-v',
    'ON_ERROR_STOP=1',
    '-U',
    'fixture',
    '-d',
    'fixture',
    '-c',
    stmt,
  )
const options = { executablePath: process.env.QA_FIREFOX || undefined }
const profile = process.env.UNPUBLISH_QA_PROFILE
const browser = profile ? undefined : await firefox.launch(options)
const contexts = []
const clients = []
const password = randomBytes(24).toString('base64url') + 'Aa1!'
const email = 'owner@example.invalid'
const connectPath = '/agent/product-unpublish/connect'
const shiftPath = '/agent-connections/shift'
const approve = 'Снять с публикации'
const decline = /^(Отклонить(?: предложение)?|Decline proposal)$/
let stage = 'register owner'

async function newPage() {
  let ctx
  if (profile) {
    const isolated = mkdtempSync(join(dirname(profile), 'login-'))
    cpSync(profile, isolated, { recursive: true })
    ctx = await firefox.launchPersistentContext(isolated, {
      ...options,
      baseURL: origin,
      locale: 'ru-RU',
    })
  } else {
    ctx = await browser.newContext({ baseURL: origin })
  }
  contexts.push(ctx)
  return ctx.newPage()
}
async function fill(page, values) {
  for (const [name, value] of Object.entries(values))
    await page.locator(`input[name="${name}"]`).fill(value)
}
async function submit(
  page,
  route,
  button = page.locator('form button[type="submit"]').first(),
  method = 'POST',
) {
  const [reply] = await Promise.all([
    page.waitForResponse(
      (r) => new URL(r.url()).pathname === route && r.request().method() === method,
    ),
    button.click(),
  ])
  assert.ok(reply.status() < 400, `${route} returned ${reply.status()}`)
}
async function login(page, account = email) {
  await page.goto('/auth/login')
  await fill(page, { email: account, password })
  await submit(page, '/auth/login')
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
}
async function language(page, locale) {
  if (await page.locator('html').getAttribute('lang') === locale) return
  await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
  await page.getByRole('menuitemradio', { name: locale === 'ru' ? 'Русский' : 'English', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
}
async function actorID(page) {
  await page.goto('/auth/profile')
  const id = await page
    .locator('#app')
    .evaluate((app) => JSON.parse(app.dataset.page).props.authuser.idExact)
  assert.match(id, /^[1-9]\d*$/)
  return id
}
function seed(owner) {
  assert.match(owner, /^[1-9]\d*$/)
  return sql(`INSERT INTO starter_products(owner_admin_id,name,description,stock,active,available,status)
    VALUES(${owner},'MCP fixture','',0,true,'','published') RETURNING id`)
}
async function newClient() {
  const cli = await connectStdio(binary, origin)
  clients.push(cli)
  return cli
}
async function tool(cli, name, args, expectedError) {
  const result = await cli.callTool(name, args)
  assert.equal(
    result.isError === true,
    Boolean(expectedError),
    `${name} ${result.structuredContent?.error ?? ''}`,
  )
  if (expectedError) assert.equal(result.structuredContent.error, expectedError)
  return result.structuredContent
}
function input(product) {
  return {
    request_id: randomUUID(),
    product_id: product,
    reason: 'Причина проверена оператором',
  }
}
const propose = (cli, args, err) => tool(cli, 'propose_unpublish', args, err)
const status = (cli, args, err) =>
  tool(cli, 'get_unpublish_request', { request_id: args.request_id }, err)
async function pair(page, cli, previous) {
  const key = { request_id: randomUUID() }
  const instruction = previous ?? await status(cli, key, 'authorization_required')
  assert.equal(instruction.verification_url, origin + connectPath)
  await page.goto(instruction.verification_url)
  await page.locator('input[name="code"]').fill(instruction.code)
  await submit(page, connectPath, page.getByRole('button', { name: /^(Подключить|Connect)$/ }))
  const retryHint = (await page.locator('html').getAttribute('lang')) === 'ru'
    ? 'Вернитесь в MCP-клиент и повторите запрос.'
    : 'Return to your MCP client and repeat the request.'
  await expect(page.getByRole('status').filter({ hasText: retryHint })).toBeVisible()
  await status(cli, key, 'not_found')
}
async function review(page, req, action) {
  await page.goto(req.review_url)
  await expect(page.locator('dd').filter({ hasText: 'MCP fixture' })).toBeVisible()
  await expect(page.getByText('Причина проверена оператором', { exact: true })).toBeVisible()
  await submit(
    page,
    new URL(req.review_url).pathname,
    page.getByRole('button', { name: action, exact: true }),
  )
  await expect(page.getByRole('button', { name: approve, exact: true })).toHaveCount(0)
}
async function capture(page, name) {
  if (process.env.MCP_QA_SCREENSHOTS) {
    await page.screenshot({ path: join(process.env.MCP_QA_SCREENSHOTS, name + '.png'),
      animations: 'disabled', mask: [page.locator('input[name="code"]')] })
  }
}
async function checkActionAppearance(page, reviewURL) {
  const original = page.viewportSize()
  for (const colorScheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme })
    await page.setViewportSize({ width: colorScheme === 'dark' ? 390 : 1280, height: 844 })
    for (const route of [connectPath, reviewURL]) {
      await page.goto(route)
      await expect(page.locator('html')).toHaveAttribute('data-theme-mode', colorScheme)
      assert.ok(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1),
      )
      if (route === connectPath) {
        const input = page.locator('input[name="code"]')
        await input.fill('ABCDE-FGHIJ')
        await input.press('Tab')
        await expect(page.getByRole('button', { name: /^(Подключить|Connect)$/ })).toBeFocused()
      } else {
        const button = page.getByRole('button', { name: approve, exact: true })
        await button.focus()
        await page.keyboard.press('Tab')
        await expect(page.getByRole('button', { name: decline, exact: true })).toBeFocused()
      }
      await capture(page, (route === connectPath ? 'connect-' : 'review-') + colorScheme)
    }
  }
  if (original) await page.setViewportSize(original)
  await page.emulateMedia({ colorScheme: null })
}

async function exportCatalog(page) {
  await page.goto('/agent-connections')
  const exportButton = page.getByRole('button', { name: /^(Export client configuration|Скачать конфигурацию клиента)$/ })
  await expect(exportButton).toBeDisabled()
  const productsCard = catalogResource(page, productLabel)
  await expect(productsCard).toBeVisible()
  const details = productsCard.getByRole('button', { name: /^(Details for |Подробнее: )/ })
  // The published-mode harness still exercises releases with the old catalog.
  if (process.env.QA_REQUIRE_COMPACT_CATALOG === '1' || (await details.isVisible())) {
    await checkCatalogDetails(page, details)
  }
  const installed = process.env.QA_DRAFT_MCP === '1' ? 7 : 4
  await expect(page.getByRole('checkbox')).toHaveCount(installed)
  for (const label of [productLabel, requestLabel, journalLabel, shiftActionLabel]) {
    await catalogResource(page, label).getByRole('checkbox').click()
  }
  await capture(page, 'catalog')
  const [download] = await Promise.all([page.waitForEvent('download'), exportButton.click()])
  assert.equal(download.suggestedFilename(), 'goadmin-mcp.json')
  const raw = readFileSync(await download.path(), 'utf8')
  const config = JSON.parse(raw)
  assert.deepEqual(Object.keys(config).sort(), ['admin_url', 'resource_paths', 'version'])
  assert.equal(config.version, 1)
  assert.equal(config.admin_url, origin)
  assert.deepEqual(config.resource_paths.toSorted(), [
    '/agent/product-events', '/agent/product-unpublish', '/agent/products', '/agent/requests',
  ])
  writeFileSync(process.env.MULTI_RESOURCE_QA_CONFIG, raw)
}

function catalogResource(page, name) {
  return page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name }) })
}

async function checkCatalogDetails(page, details) {
  const productRow = catalogResource(page, productLabel)
  const individualLink = productRow.locator('a[href="/agent/products/connect"]')
  const inlineActions = (await productRow.locator('[data-agent-catalog-actions]').count()) === 1
  const shift = page.locator('header a[href="/agent-connections/shift"]')
  const shortAccess = /15 minutes|15 минут/
  const hasShift = await shift.isVisible()
  if (hasShift) {
    await expect(page.getByText(/8 hours|8 часов/)).toBeVisible()
    await expect(page.getByText(shortAccess)).not.toBeVisible()
    if (inlineActions) await expect(individualLink).toBeVisible()
    else await expect(individualLink).not.toBeVisible()
  }
  await expect(page.getByText('products:read', { exact: true })).not.toBeVisible()
  await expect(page.getByText('search_products', { exact: true })).not.toBeVisible()
  await details.focus()
  await details.press('Enter')

  const dialog = page.getByRole('dialog', { name: productLabel })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText(/^(Allow this client to read your product catalog\.|Разрешить этому клиенту читать ваш каталог товаров\.)$/)).toBeVisible()
  await expect(dialog.getByText('products:read', { exact: true })).toBeVisible()
  await expect(dialog.getByText('search_products', { exact: true })).toBeVisible()
  await expect(dialog.getByText(/\bcategory\b/).first()).toBeVisible()
  if (hasShift) {
    const dialogLink = dialog.locator('a[href="/agent/products/connect"]')
    if (inlineActions) await expect(dialogLink).not.toBeVisible()
    else await expect(dialogLink).toBeVisible()
    await expect(dialog.getByText(shortAccess)).toBeVisible()
  }
  await capture(page, 'catalog-details')

  const viewport = page.viewportSize()
  try {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(() => dialog.evaluate((element) => {
      const bounds = element.getBoundingClientRect()
      return bounds.left >= -1 && bounds.right <= window.innerWidth + 1 &&
        element.scrollWidth <= element.clientWidth + 1 &&
        document.documentElement.scrollWidth <= window.innerWidth + 1
    })).toBe(true)
    await capture(page, 'catalog-details-mobile')
    await page.emulateMedia({ colorScheme: 'dark' })
    await expect(dialog).toBeVisible()
    await capture(page, 'catalog-details-mobile-dark')
    await page.emulateMedia({ colorScheme: null })
    await checkCatalogDetailsWithLongTitle(page)
    await page.keyboard.press('Escape')
    await expect(dialog).not.toBeVisible()
    await expect(details).toBeFocused()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1))
    if (inlineActions) {
      const catalogRow = process.env.QA_DRAFT_MCP === '1'
        ? catalogResource(page, /^(Attach a draft image|Прикреплять изображение к черновику товара)$/)
        : productRow
      await expect.poll(() => catalogRow.evaluate((row) => {
        const checkbox = row.querySelector('[role="checkbox"]').getBoundingClientRect()
        const heading = row.querySelector('h2').getBoundingClientRect()
        const actions = row.querySelector('[data-agent-catalog-actions]').getBoundingClientRect()
        return checkbox.right < heading.left && heading.right <= actions.left && actions.top <= heading.top
      })).toBe(true)
    }
    await capture(page, 'catalog-mobile')
  } finally {
    await page.emulateMedia({ colorScheme: null })
    if (viewport) await page.setViewportSize(viewport)
  }
  console.log('PASS compact catalog and keyboard-accessible details at 390px')
}

async function checkCatalogDetailsWithLongTitle(page) {
  const dialog = page.getByRole('dialog')
  const title = dialog.getByRole('heading', { level: 2 })
  const originalTitle = await title.textContent()
  const viewport = page.viewportSize()
  try {
    await page.setViewportSize({ width: 390, height: 380 })
    await title.evaluate((element) => {
      element.textContent = 'Inventory access for approved operators and configured catalog regions. '.repeat(10)
    })
    const scrollRegion = dialog.getByRole('region', { name: /^(Connection details|Подробности подключения)$/ })
    await expect.poll(() => scrollRegion.evaluate((element) =>
      element.clientHeight > 80 && element.scrollHeight > element.clientHeight,
    )).toBe(true)
    await scrollRegion.focus()
    const toolName = dialog.getByText('get_product', { exact: true })
    for (let step = 0; step < 12; step++) {
      if (await toolName.evaluate(node => {
        const item = node.getBoundingClientRect()
        const region = node.closest('[tabindex="0"]').getBoundingClientRect()
        return item.bottom > region.top && item.top < region.bottom
      })) break
      const previous = await scrollRegion.evaluate(element => element.scrollTop)
      await page.keyboard.press('PageDown')
      await expect.poll(() => scrollRegion.evaluate(element => element.scrollTop)).toBeGreaterThan(previous)
    }
    await expect(toolName).toBeInViewport()
    await expect(dialog.getByRole('button', { name: /^(Close|Закрыть)$/ })).toBeInViewport()
  } finally {
    await title.evaluate((element, text) => { element.textContent = text }, originalTitle)
    await dialog.getByRole('region', { name: /^(Connection details|Подробности подключения)$/ })
      .evaluate((element) => { element.scrollTop = 0 })
    if (viewport) await page.setViewportSize(viewport)
  }
}

async function enterShiftCode(page, start) {
  assert.equal(start.$goadmin.next_action.kind, 'open_connection')
  assert.equal(start.verification_url, origin + shiftPath)
  await page.goto(start.verification_url)
  const verify = page.getByRole('button', { name: /^(Verify code|Проверить код)$/ })
  const code = page.locator('input[name="code"]')
  await code.fill(start.code)
  await expect(verify).toBeEnabled()
  // Enter only checks the pairing code. It cannot approve resources.
  const verifyResponse = page.waitForResponse(r =>
    new URL(r.url()).pathname === shiftPath + '/verify' && r.request().method() === 'POST')
  await code.press('Enter')
  const verification = await verifyResponse
  assert.equal(verification.status(), 200)
  await expect(page.getByRole('heading', {
    name: /^(Choose which access to allow|Выберите, какие доступы разрешить)$/,
  })).toBeFocused()
  return verification.json()
}

async function shiftConsent(page, start, selection, { loseReply = false, scope = 'all' } = {}) {
  const verification = await enterShiftCode(page, start)
  const resources = verification.resources
  assert.equal(resources.some(resource => resource.policy === 'read'), scope !== 'action')
  assert.equal(resources.some(resource => resource.policy === 'confirmed'), scope !== 'reads')
  const groups = page.locator('fieldset').filter({ has: page.locator('[data-operation-path]') })
  const groupedList = await page.locator('[data-agent-permission-list]').count() > 0
  const expectedGroups = resources.map((resource) => {
    if (!groupedList) return resource.group
    const name = resource.group?.toLowerCase()
    if (resource.operationId === 'starter.product-unpublish' || ['products', 'product-events'].includes(name))
      return 'Products'
    return resource.group
  })
  await expect(groups).toHaveCount(new Set(expectedGroups).size)
  const boxes = page.locator('[data-operation-path]').getByRole('checkbox')
  await expect(boxes).toHaveCount({ action: 1, reads: 2, mixed: 2, all: 4 }[scope])
  const allow = page.getByRole('button', { name: /^(Allow selected access|Разрешить выбранные доступы)$/ })
  await expect(allow).toBeDisabled()
  for (const box of await boxes.all()) await expect(box).not.toBeChecked()
  const firstBox = page.getByRole('checkbox', { name: selection[0] })
  await firstBox.focus()
  await expect(firstBox).toBeFocused()
  await page.keyboard.press('Space')
  await expect(firstBox).toBeChecked()
  for (const name of selection) await page.getByRole('checkbox', { name }).check()
  if (scope === 'all') await checkShiftConsentAppearance(page, firstBox, selection, verification)
  if (loseReply) {
    let approvals = 0
    let statusReads = 0
    const approveURL = origin + shiftPath + '/approve'
    const statusURL = origin + shiftPath + '/status/*'
    await page.route(approveURL, async route => {
      assert.equal(route.request().method(), 'POST')
      approvals++
      assert.equal((await route.fetch()).status(), 200)
      await route.abort('failed')
    })
    await page.route(statusURL, route => {
      statusReads++
      if (statusReads === 1) {
        return route.fulfill({ status: 503, contentType: 'application/json', body: '{"error":"unavailable"}' })
      }
      return route.continue()
    })
    await allow.click()
    const lookup = page.getByRole('button', { name: /^(Check result|Проверить результат)$/ })
    await expect(lookup).toBeVisible()
    await lookup.click()
    await expect(page.getByText(/^(Shift access granted\.|Доступ на смену разрешён\.)$/)).toBeVisible()
    assert.equal(approvals, 1)
    assert.equal(statusReads, 2)
    await page.unroute(approveURL)
    await page.unroute(statusURL)
  } else {
    await submit(page, shiftPath + '/approve', allow)
  }
  await expect(page.getByText(/^(Shift access granted\.|Доступ на смену разрешён\.)$/)).toBeVisible()
}

async function checkShiftConsentAppearance(page, firstBox, selection, verification) {
  const viewport = page.viewportSize()
  const originalLocale = await page.locator('html').getAttribute('lang')
  const summary = page.getByRole('complementary', { name: /^(Access summary|Выбранные доступы)$/ })
  const selectedNames = async () => (await summary.getByRole('listitem').allTextContents())
    .map(name => name.replace(/\s+/g, ' ').trim())
  for (const locale of ['ru', 'en']) {
    await language(page, locale)
    await expect(page.getByText(locale === 'ru'
      ? 'Разрешить этому клиенту читать ваш каталог товаров.'
      : 'Allow this client to read your product catalog.', { exact: true })).toBeVisible()
    for (const width of [390, 768, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      for (const colorScheme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme })
        await expect(page.locator('html')).toHaveAttribute('data-theme-mode', colorScheme)
        await firstBox.focus()
        await expect(firstBox).toBeFocused()
        await page.keyboard.press('Space')
        await expect(firstBox).not.toBeChecked()
        await expect.poll(async () => (await selectedNames()).some(name => selection[0].test(name))).toBe(false)
        await page.keyboard.press('Space')
        await expect(firstBox).toBeChecked()
        for (const name of selection) {
          await expect.poll(async () => (await selectedNames()).some(selected => name.test(selected))).toBe(true)
        }
        await expect(summary.getByText(/^(Code expires at|Код действует до)$/)).toBeVisible()
        await expect(summary.getByText(/^(Estimated access expiry|Ориентировочное окончание доступа)$/)).toBeVisible()
        const times = await summary.locator('time').evaluateAll(nodes => nodes.map(node => node.dateTime))
        assert.deepEqual(times, [verification.expected_access_expires_at, verification.expires_at])
        const overflow = await page.evaluate(() => {
          if (document.documentElement.scrollWidth <= window.innerWidth + 1) return []
          return [...document.querySelectorAll('#app *')]
            .map(node => ({ tag: node.tagName, rect: node.getBoundingClientRect(), classes: node.getAttribute('class') }))
            .filter(({ rect }) => rect.width && rect.right > window.innerWidth + 1)
            .slice(0, 8)
            .map(({ tag, rect, classes }) => `${tag} +${Math.round(rect.right - window.innerWidth)}px ${classes ?? ''}`)
        })
        assert.deepEqual(overflow, [], `shift consent at ${width}px in ${colorScheme} theme and ${locale}`)
        await capture(page, `shift-consent-${locale}-${width}-${colorScheme}`)
      }
    }
  }
  if (viewport) await page.setViewportSize(viewport)
  await page.emulateMedia({ colorScheme: null })
  await language(page, originalLocale)
  console.log('PASS keyboard, selection summary, and expiry labels at 390/768/1440 in RU/EN and light/dark')
}

const shiftActionLabel = /^(Unpublish product|Снятие товара с публикации)$/
const productLabel = /^(Product connections|Подключения к товарам)$/
const requestLabel = /^(Request connections|Подключения к заявкам)$/
const journalLabel = /^(Product journal connections|Подключения к журналу товаров)$/

async function clientForPaths(paths) {
  const configPath = process.env.MULTI_RESOURCE_QA_CONFIG
  const config = JSON.parse(readFileSync(configPath, 'utf8'))
  config.resource_paths = paths
  writeFileSync(configPath, JSON.stringify(config))
  const cli = await connectStdio(process.env.MULTI_RESOURCE_QA_CLI, origin)
  clients.push(cli)
  return cli
}

async function reconnectShiftAction(page, cli, args) {
  let result = await status(cli, args, 'authorization_expired')
  if (!result.verification_url) result = await status(cli, args, 'authorization_expired')
  assert.equal(result.$goadmin.resume.request_id, args.request_id)
  await shiftConsent(page, result, [shiftActionLabel], { scope: 'action' })
  return status(cli, args)
}

async function rejectLiveShiftAfterCanonicalLoginEnd(page, owner) {
  const activeLogins = () => sql(`SELECT l.id FROM auth_sessions l
    JOIN administrations a ON a.subject_id=l.subject_id
    WHERE a.id=${owner} AND l.realm='admin' AND l.scope='authenticated' AND l.revoked_at IS NULL`)
    .split('\n').filter(Boolean)
  const existing = new Set(activeLogins())
  const isolated = await newPage()
  await login(isolated)
  const fresh = activeLogins().filter(id => !existing.has(id))
  assert.equal(fresh.length, 1, 'the disposable fixture must identify exactly one new native login')
  assert.match(fresh[0], /^[0-9a-f-]{36}$/)

  const cli = await clientForPaths(['/agent/products', '/agent/product-unpublish'])
  const args = input(seed(owner))
  await shiftConsent(isolated, await status(cli, args, 'authorization_required'),
    [productLabel, shiftActionLabel], { scope: 'mixed' })
  assert.equal((await propose(cli, args)).status, 'pending')
  const read = { product_id: args.product_id }
  assert.equal((await tool(cli, 'get_product', read)).id, args.product_id)

  // Model revocation from outside this process, without the browser logout
  // hook. The first action status still uses the bearer issued above.
  assert.equal(sql(`UPDATE auth_sessions SET revoked_at=clock_timestamp()
    WHERE id='${fresh[0]}' AND revoked_at IS NULL RETURNING id`), fresh[0])
  const ended = await status(cli, args, 'authorization_expired')
  assert.equal(ended.$goadmin.resume.request_id, args.request_id)
  assert.equal(sql(`SELECT state FROM admin_confirmed_actions WHERE request_id='${args.request_id}'
    AND binding_id IS NULL AND normalized_input IS NULL AND review_fields IS NULL`), 'expired')
  await tool(cli, 'get_product', read, 'authorization_expired')
  const replacement = await status(cli, args, 'authorization_expired')
  assert.equal(replacement.$goadmin.resume.request_id, args.request_id)
  await shiftConsent(page, replacement, [productLabel, shiftActionLabel], { scope: 'mixed' })
  assert.equal((await status(cli, args)).status, 'expired')
  assert.equal(sql(`SELECT status FROM starter_products WHERE id=${args.product_id}`), 'published')
  assert.equal(sql(`SELECT count(*) FROM starter_product_events WHERE product_id='${args.product_id}'`), '0')
  console.log('PASS a live bearer detects original login revocation, closes sibling access and expires the original UUID')
}

async function multiResourceAcceptance(page, cli, owner) {
  const names = async () => (await cli.listTools()).tools.map((entry) => entry.name).sort()
  const tools = ['get_product', 'get_product_event', 'get_request', 'get_unpublish_request',
    'propose_unpublish', 'search_product_events', 'search_products', 'search_requests']
  assert.deepEqual(await names(), tools)
  async function consent(name, args, path, start = undefined) {
    start ??= await tool(cli, name, args, 'authorization_required')
    assert.equal(start.$goadmin.next_action.kind, 'open_connection')
    assert.equal(start.verification_url, origin + path + '/connect')
    await page.goto(start.verification_url)
    await page.locator('input[name="code"]').fill(start.code)
    await submit(page, path + '/connect', page.getByRole('button', { name: /^(Allow reading|Разрешить чтение)$/ }))
  }

  const product = seed(owner)
  const query = { query: 'MCP fixture', status: 'published' }
  const firstPairing = await tool(cli, 'search_products', query, 'authorization_required')
  const grouped = firstPairing.verification_url === origin + shiftPath
  if (process.env.QA_REQUIRE_SHIFT === '1') assert.ok(grouped, 'candidate did not advertise MCP shift access')
  if (grouped) {
    await language(page, 'ru')
    await shiftConsent(page, firstPairing, [productLabel, requestLabel,
      journalLabel, shiftActionLabel],
    { loseReply: true })
  } else {
    await consent('search_products', query, '/agent/products', firstPairing)
  }
  const found = await tool(cli, 'search_products', query)
  assert.ok(found.rows.some(row => row.id === product))
  const item = await tool(cli, 'get_product', { product_id: product })
  assert.deepEqual(Object.keys(item).filter(key => key !== '$goadmin').sort(), ['category', 'id', 'name', 'status', 'stock'])
  if (!grouped) await consent('search_requests', {}, '/agent/requests')
  const requests = await tool(cli, 'search_requests', {})
  assert.ok(requests.rows.length > 0)
  assert.ok(requests.rows.every(row => !Object.hasOwn(row, 'reason')))
  const request = await tool(cli, 'get_request', { request_id: requests.rows[0].id })
  assert.equal(request.reason, null)

  if (!grouped) await pair(page, cli)
  const args = input(product)
  const pending = await propose(cli, args)
  assert.equal(pending.$goadmin.next_action.kind, 'open_review')
  await page.goto(pending.review_url)
  let decisions = 0
  let failedStatusReads = 0
  await page.route(pending.review_url, async route => {
    if (route.request().method() === 'GET' && !failedStatusReads) {
      failedStatusReads++
      return route.fulfill({ status: 503, contentType: 'application/json', body: '{"error":"unavailable"}' })
    }
    if (route.request().method() !== 'POST') return route.continue()
    decisions++
    const reply = await route.fetch()
    assert.equal(reply.status(), 200)
    // The server has committed. Drop its reply before the browser sees it.
    await route.abort('failed')
  })
  await page.getByRole('button', { name: approve, exact: true }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  const lookup = page.getByRole('link', { name: /^(Check result|Проверить результат)$/ })
  await expect(lookup).toHaveAttribute('href', new URL(pending.review_url).pathname)
  await capture(page, 'unknown-after-commit')
  const [unavailable] = await Promise.all([page.waitForResponse(response =>
    response.url() === pending.review_url && response.request().method() === 'GET'), lookup.click()])
  assert.equal(unavailable.status(), 503)
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(lookup).toHaveAttribute('aria-busy', 'false')
  await lookup.click()
  await expect(page.getByRole('button', { name: approve, exact: true })).toHaveCount(0)
  await expect(page.locator('[role="status"] ~ a[href="/product-events"]')).toBeVisible()
  await capture(page, 'result')
  await page.unroute(pending.review_url)
  assert.equal(decisions, 1)
  assert.equal(failedStatusReads, 1)
  const terminal = await status(cli, args)
  assert.equal(terminal.status, 'succeeded')
  assert.equal(terminal.$goadmin.next_action.kind, 'stop')
  assert.deepEqual(await propose(cli, args), terminal)
  const eventsArgs = { product_id: product, action: 'unpublish' }
  if (!grouped) await consent('search_product_events', eventsArgs, '/agent/product-events')
  const journal = await tool(cli, 'search_product_events', eventsArgs)
  assert.equal(journal.total, 1)
  assert.equal(journal.rows[0].id, terminal.event_id)
  assert.equal((await tool(cli, 'get_product_event', { event_id: terminal.event_id })).reason, args.reason)
  assert.equal(sql(`SELECT status||':'||revision FROM starter_products WHERE id=${product}`), 'draft:2')
  assert.equal(sql(`SELECT count(*) FROM admin_confirmed_actions WHERE request_id='${args.request_id}'`), '1')
  assert.equal(sql(`SELECT count(*) FROM starter_product_events WHERE action='unpublish' AND product_id='${product}'`), '1')
  await page.goto('/agent-connections')
  const requestsCard = catalogResource(page, requestLabel)
  const revoke = requestsCard.getByRole('button', { name: /^(Revoke|Отозвать)$/ })
  await expect(revoke).toHaveCount(1)
  await revoke.click()
  await expect(revoke).toHaveCount(0)
  if (grouped) {
    const closed = (await cli.callTool('search_requests', {})).structuredContent
    assert.ok(['authorization_expired', 'denied'].includes(closed.error), closed.error)
    assert.equal(closed.verification_url, undefined)
    const refused = await tool(cli, 'search_requests', {}, 'denied')
    assert.equal(refused.verification_url, undefined)
  } else {
    const closed = await tool(cli, 'search_requests', {}, 'authorization_expired')
    assert.equal(closed.$goadmin.next_action.kind, 'open_connection')
  }
  assert.equal((await tool(cli, 'get_product', { product_id: product })).status, 'draft')
  assert.deepEqual(await names(), tools)
  if (grouped) {
    const second = await connectStdio(process.env.MULTI_RESOURCE_QA_CLI, origin)
    clients.push(second)
    const newPairing = await tool(second, 'get_product', { product_id: product }, 'authorization_required')
    await language(page, 'en')
    await shiftConsent(page, newPairing, [productLabel])
    await language(page, 'ru')
    assert.equal((await tool(second, 'get_product', { product_id: product })).status, 'draft')
    const unselected = await tool(second, 'search_requests', {}, 'denied')
    assert.equal(unselected.verification_url, undefined)
    console.log('PASS one code, one shift consent, safe consent recovery, unselected and revoked roles denied')
  }
  console.log('PASS Products, confirmed unpublish, immutable receipt and journal, independent Requests')
  return grouped
}

async function restrictedOperator(owner, withShift) {
  const address = 'operator@example.invalid'
  const slug = 'unpublish-pilot-operator'
  await owner.goto('/admins/create')
  await fill(owner, {
    name: 'Operator',
    email: address,
    username: 'pilotoperator',
    password,
    passwordConfirm: password,
  })
  await submit(owner, '/admins/create')
  await expect(owner).toHaveURL(/\/admins\/\d+$/)
  await owner.goto('/roles/create')
  await fill(owner, {
    name: 'Fixture operator',
    slug,
    description: 'Unpublish permission test',
  })
  await permissionCheckbox(owner, 'dashboard:read').click()
  await permissionCheckbox(owner, 'products:unpublish').click()
  if (withShift) {
    await permissionCheckbox(owner, 'products:read').click()
    await permissionCheckbox(owner, 'requests:read').click()
  }
  await submit(owner, '/roles')
  await owner.goto('/roles')
  await owner
    .getByRole('row')
    .filter({ hasText: slug })
    .getByRole('link', { name: /^(Просмотр|View)$/ })
    .click()
  await expect(owner).toHaveURL(/\/roles\/\d+(?:\?.*)?$/)
  const role = new URL(owner.url()).pathname
  await owner.getByPlaceholder(/Имя, фамилия или email|Name or email/i).fill(address)
  await Promise.all([
    owner.waitForResponse((r) => new URL(r.url()).pathname === role + '/admins/search'),
    owner.getByRole('button', { name: /^(Фильтр|Filter)$/ }).click(),
  ])
  const row = owner.getByText(address, { exact: true }).locator('xpath=ancestor::div[.//button][1]')
  await submit(
    owner,
    role + '/admins/attach',
    row.getByRole('button', { name: /^(Назначить|Assign)$/ }),
  )
  const page = await newPage()
  await login(page, address)
  return { page, role }
}

async function rejectShiftReadAfterRoleRemoval(owner, restricted, product) {
  const client = await clientForPaths(['/agent/products', '/agent/requests'])
  const query = { product_id: product }
  const start = await tool(client, 'get_product', query, 'authorization_required')
  await shiftConsent(restricted.page, start, [productLabel, requestLabel], { scope: 'reads' })
  assert.equal((await tool(client, 'get_product', query)).id, product)
  await tool(client, 'search_requests', {})
  async function toggleProductRead() {
    await owner.goto(restricted.role + '/edit')
    await permissionCheckbox(owner, 'products:read').click()
    await submit(owner, restricted.role, owner.locator('form button[type="submit"]').first(), 'PUT')
  }
  const pendingClient = await clientForPaths(['/agent/products'])
  const pending = await tool(pendingClient, 'get_product', query, 'authorization_required')
  const consentPage = await restricted.page.context().newPage()
  await enterShiftCode(consentPage, pending)
  await consentPage.getByRole('checkbox', { name: productLabel }).check()
  await toggleProductRead()
  const allow = consentPage.getByRole('button', { name: /^(Allow selected access|Разрешить выбранные доступы)$/ })
  await allow.click()
  await expect(consentPage.getByRole('alert')).toHaveText(
    /^(There is no available access for this request\.|Для этого запроса нет доступных ресурсов\.)$/,
  )
  await expect(allow).toBeDisabled()
  await consentPage.getByRole('button', { name: /^(Deny request|Отклонить запрос)$/ }).click()
  await expect(consentPage.getByRole('heading', {
    name: /^(Shift access denied\.|В доступе на смену отказано\.)$/,
  })).toBeVisible()
  await tool(pendingClient, 'get_product', query, 'denied')
  await consentPage.close()
  await tool(client, 'get_product', query, 'denied')
  await tool(client, 'search_requests', {})
  await toggleProductRead()
  const denied = await tool(client, 'get_product', query, 'authorization_expired')
  assert.equal(denied.verification_url, undefined)
  await tool(client, 'get_product', query, 'denied')
  await tool(client, 'search_requests', {})
  console.log('PASS loss and restoration of Products permission leaves revoked scope closed and Requests active')
  console.log('PASS losing every eligible permission leaves pending consent available for denial')
}

try {
  const page = await newPage()
  await page.goto('/auth/register')
  await fill(page, {
    name: 'Owner',
    lastName: 'Fixture',
    email,
    username: 'pilotowner',
    password,
    passwordConfirm: password,
    setupToken: process.env.FIRST_ADMIN_SETUP_TOKEN,
  })
  await submit(page, '/auth/register')
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
  const owner = await actorID(page)
  if (profile) {
    const cookie = (await page.context().cookies()).find((c) => c.name === '__Host-goadmin_session')
    assert.ok(
      cookie?.secure && cookie.httpOnly && cookie.path === '/' && cookie.domain === 'localhost',
    )
  }
  const first = await newClient()
  assert.deepEqual((await first.listTools()).tools.map((t) => t.name).sort(), [
    'get_unpublish_request',
    'propose_unpublish',
  ])
  await pair(page, first)
  stage = 'immutable proposal and receipt'
  const id = seed(owner)
  const args = input(id)
  const req = await propose(first, args)
  assert.equal(req.status, 'pending')
  assert.deepEqual(await propose(first, args), req)
  await propose(first, { ...args, reason: 'Другая причина' }, 'conflict')
  assert.equal(sql(`SELECT status FROM starter_products WHERE id=${id}`), 'published')
  const otherLogin = await newPage()
  await login(otherLogin)
  const wrong = await otherLogin.goto(req.review_url)
  assert.ok([403, 404].includes(wrong.status()))
  const sameOperator = await newClient()
  await pair(otherLogin, sameOperator)
  await status(sameOperator, args, 'not_found')
  await propose(sameOperator, args, 'not_found')
  if (profile) await checkActionAppearance(page, req.review_url)
  await review(page, req, approve)
  if (process.env.UNPUBLISH_QA_JOURNAL) {
    const journal = page.locator('[role="status"] ~ a[href="/product-events"]')
    await expect(journal).toBeVisible()
    await page.reload()
    await expect(journal).toBeVisible()
    await journal.click()
    await expect(page).toHaveURL(/\/product-events$/)
  }
  const receipt = await status(first, args)
  assert.equal(receipt.status, 'succeeded')
  assert.deepEqual(await status(sameOperator, args), receipt)
  assert.ok(/^[1-9]\d*$/.test(receipt.event_id))
  assert.equal(sql(`SELECT status||':'||revision FROM starter_products WHERE id=${id}`), 'draft:2')
  assert.equal(
    sql(
      `SELECT reason FROM starter_product_events WHERE product_id='${id}' AND action='unpublish'`,
    ),
    args.reason,
  )
  assert.deepEqual(await propose(first, args), receipt)
  console.log('PASS browser approval, isolated login, unchanged proposal, single event and replay')

  let grouped = false
  if (process.env.MULTI_RESOURCE_QA_CLI) {
    stage = 'one client, four independent resources'
    await exportCatalog(page)
    const multi = await connectStdio(process.env.MULTI_RESOURCE_QA_CLI, origin)
    clients.push(multi)
    grouped = await multiResourceAcceptance(page, multi, owner)
  }

  stage = 'status while the database is unavailable'
  compose('pause', 'postgres')
  try {
    await status(first, args, 'outcome_unknown')
  } finally {
    compose('unpause', 'postgres')
  }
  await expect
    .poll(
      () => {
        try {
          return sql('SELECT 1')
        } catch {
          return ''
        }
      },
      { timeout: 60000 },
    )
    .toBe('1')
  await expect
    .poll(
      async () => {
        const reply = await first.callTool('get_unpublish_request', {
          request_id: args.request_id,
        })
        if (reply.isError) assert.equal(reply.structuredContent.error, 'outcome_unknown')
        return reply.structuredContent
      },
      { timeout: 60000 },
    )
    .toEqual(receipt)
  console.log('PASS unavailable database, then recovery of the same committed event')

  stage = 'decline and stale version'
  const id2 = seed(owner)
  const rejected = input(id2)
  await review(page, await propose(first, rejected), decline)
  assert.equal((await propose(first, rejected)).status, 'declined')
  const stale = input(id2)
  const pending = await propose(first, stale)
  sql(`UPDATE starter_products SET revision=revision+1 WHERE id=${id2}`)
  await review(page, pending, approve)
  assert.equal((await status(first, stale)).status, 'conflict')
  assert.equal(sql(`SELECT status FROM starter_products WHERE id=${id2}`), 'published')

  stage = 'loss of the operator permission'
  const restricted = await restrictedOperator(page, grouped)
  const operatorID = await actorID(restricted.page)
  const restrictedClient = await newClient()
  await pair(restricted.page, restrictedClient)
  if (process.env.UNPUBLISH_QA_JOURNAL) {
    const permitted = await propose(restrictedClient, input(seed(operatorID)))
    await review(restricted.page, permitted, approve)
    await expect(
      restricted.page.locator('[role="status"] ~ a[href="/product-events"]'),
    ).toHaveCount(0)
  }
  const scoped = input(seed(operatorID))
  await propose(restrictedClient, args, 'not_found')
  const original = await propose(restrictedClient, scoped)
  await restricted.page.goto(original.review_url)
  await page.goto(restricted.role + '/edit')
  await permissionCheckbox(page, 'products:unpublish').click()
  await submit(page, restricted.role, page.locator('form button[type="submit"]').first(), 'PUT')
  const [denial] = await Promise.all([
    restricted.page.waitForResponse(
      (r) => r.url() === original.review_url && r.request().method() === 'POST',
    ),
    restricted.page.getByRole('button', { name: approve, exact: true }).click(),
  ])
  assert.ok(
    [401, 403, 404].includes(denial.status()),
    'review form opened before role removal must be denied',
  )
  assert.equal(
    sql(`SELECT status FROM starter_products WHERE id=${scoped.product_id}`),
    'published',
  )
  console.log(
    'PASS decline, concurrent edit, owner scope and removal of products:unpublish before confirmation',
  )
  if (grouped) await rejectShiftReadAfterRoleRemoval(page, restricted, scoped.product_id)
  if (grouped) {
    stage = 'canonical login end with live shift bearers'
    await rejectLiveShiftAfterCanonicalLoginEnd(page, owner)
  }

  stage = 'closed connections and deadline'
  const ended = input(id2)
  const open = await propose(first, ended)
  assert.equal(open.status, 'pending')
  let shiftAction
  let endedShift
  if (grouped) {
    shiftAction = await clientForPaths(['/agent/product-unpublish'])
    endedShift = input(seed(owner))
    await shiftConsent(page, await status(shiftAction, endedShift, 'authorization_required'),
      [shiftActionLabel], { scope: 'action' })
    assert.equal((await propose(shiftAction, endedShift)).status, 'pending')
  }
  await page.goto('/auth/profile')
  await page.locator('[data-profile-menu-trigger]').click()
  await page.getByRole('menuitem', { name: /^(Выйти|Log out|Logout|Sign out)$/i }).click()
  await expect(page).toHaveURL(/\/auth\/login/)
  // Observe the browser logout before a subsequent device call can retire the grant.
  assert.equal(
    sql(`SELECT state FROM admin_confirmed_actions WHERE actor_admin_id=${owner}
      AND request_id='${ended.request_id}' AND binding_id IS NULL AND normalized_input IS NULL AND review_fields IS NULL`),
    'expired',
  )
  const expired = await status(first, ended, 'authorization_expired')
  assert.equal(expired.$goadmin.resume.request_id, ended.request_id)
  await login(page)
  await pair(page, first, expired)
  assert.equal((await status(first, ended)).status, 'expired')
  if (shiftAction) {
    assert.equal(sql(`SELECT state FROM admin_confirmed_actions WHERE request_id='${endedShift.request_id}'`), 'expired')
    assert.equal((await reconnectShiftAction(page, shiftAction, endedShift)).status, 'expired')
    console.log('PASS logout ends action-only shift and original pending request')
  }
  await page.goto(open.review_url)
  await expect(page.getByRole('button', { name: approve, exact: true })).toHaveCount(0)
  const deadline = input(id2)
  const expiring = await propose(first, deadline)
  await page.goto(expiring.review_url)
  if (process.env.QA_NATURAL_EXPIRY === '1') {
    console.log('Waiting for the original 15-minute connection deadline')
    await delay(901000)
  } else {
    sql(`UPDATE admin_confirmed_actions SET created_at=statement_timestamp()-interval '16 minutes',
      expires_at=statement_timestamp()-interval '1 minute' WHERE request_id='${deadline.request_id}'`)
  }
  await page.reload()
  await expect(page.getByRole('button', { name: approve, exact: true })).toHaveCount(0)
  assert.equal(sql(`SELECT status FROM starter_products WHERE id=${id2}`), 'published')
  console.log('PASS original login and confirmation deadline')

  stage = 'recovery after a process restart'
  sql(`DELETE FROM starter_products WHERE id=${id}`)
  compose('restart', 'admin')
  await expect
    .poll(
      async () => {
        try {
          return (await fetch(origin + '/healthz')).ok
        } catch {
          return false
        }
      },
      { timeout: 90000 },
    )
    .toBe(true)
  const fresh = await newClient()
  await pair(page, fresh)
  assert.deepEqual(await status(fresh, args), receipt)
  if (shiftAction) {
    const recovered = await reconnectShiftAction(page, shiftAction, args)
    assert.equal(recovered.status, receipt.status)
    assert.equal(recovered.event_id, receipt.event_id)
    console.log('PASS server restart requires a new shift and preserves the original receipt')
  }
  console.log('PASS exact result and event after deletion, restart and fresh pairing')
  if (process.env.QA_DRAFT_MCP === '1') {
    stage = 'delegated draft and image through stdio over trusted HTTPS'
    const config = { url: origin, modules: ['product-image-mcp'], dropDraftReply: true }
    const client = await clientForPaths(['/agent/draft-products', '/agent/products-edit-draft', '/agent/products-attach-image'])
    await draftProductMCP({ page, context: page.context(), config, ownedSQL: (_, statement) => sql(statement), client })
    console.log('PASS delegated draft recovery, private upload, browser preview and revoke over trusted HTTPS')
  }
} catch (error) {
  console.error('FAILED ' + stage)
  throw error
} finally {
  for (const c of clients) await c.close()
  for (const ctx of contexts) await ctx.close()
  await browser?.close()
}
