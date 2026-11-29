// Inspect the six real companion pages on a retained browser-smoke installation.
// Run after design-reference.mjs or provide another published Product visible to the smoke admin.
import assert from 'node:assert/strict'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { chromium, expect } from 'playwright/test'
import { appearanceGeometry } from './appearance-visual.mjs'

const settle = page => page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))))

async function firstLink(page, selector, origin) {
  const link = page.locator(selector).first()
  await expect(link).toBeAttached()
  const href = new URL(await link.getAttribute('href'), origin)
  assert.equal(href.origin, origin)
  return href.pathname + href.search
}

async function inspect(page, name, url, width, capture, output) {
  const response = await page.goto(url)
  assert.equal(response.status(), 200, name)
  await expect(page.locator('h1, main label, form label').first()).toBeVisible()
  // Wait for actual table rows where the resource loads its grid asynchronously.
  if (name.endsWith('-list')) await expect(page.locator('tbody tr a[href]').first()).toBeVisible()
  if (name.endsWith('-edit')) await expect(page.locator('form input:not([type="hidden"])').first()).toBeVisible()
  await settle(page)
  const { scrollWidth, heading, locale, density, theme, targets } = await appearanceGeometry(page)
  assert.ok(scrollWidth <= width + 1, name + ' document overflow ' + scrollWidth)
  assert.ok(heading?.contrast >= 4.5, name + ' heading or field label contrast ' + heading?.contrast)
  const coarse = await page.evaluate(() => matchMedia('(pointer: coarse)').matches)
  assert.equal(coarse, width === 390)
  if (coarse) {
    assert.ok(targets.length > 0, name + ' has measurable controls')
    assert.deepEqual(targets.filter(t => t.width < 43.9 || t.height < 43.9), [], name + ' coarse target size')
  }
  const entry = { name, width, scrollWidth, locale, density, theme, coarse, headingOrLabelContrast: heading.contrast,
    measuredControls: targets.length }
  if (capture) {
    entry.screenshot = width + '-' + name + '.png'
    await page.screenshot({ path: path.join(output, entry.screenshot), animations: 'disabled' })
  }
  return entry
}

async function listeners(cdp) {
  await cdp.send('HeapProfiler.collectGarbage')
  const counts = {}
  for (const target of ['window', 'document', 'document.body']) {
    const { result } = await cdp.send('Runtime.evaluate', { expression: target, objectGroup: 'design-listeners' })
    const { listeners } = await cdp.send('DOMDebugger.getEventListeners', { objectId: result.objectId })
    counts[target] = {}
    for (const listener of listeners) counts[target][listener.type] = (counts[target][listener.type] || 0) + 1
  }
  await cdp.send('Runtime.releaseObjectGroup', { objectGroup: 'design-listeners' })
  return { persistentTargets: counts, total: (await cdp.send('Memory.getDOMCounters')).jsEventListeners }
}

async function dialogCycles(page, product, report) {
  await page.goto(product)
  const back = page.getByRole('link', { name: /^(Back to list|К списку)$/ })
  await expect(back).toBeVisible()
  await expect(back.locator('button')).toHaveCount(0)
  const trigger = page.getByRole('button', { name: /^(Unpublish|Снять с публикации)$/ })
  const dialog = page.locator('[data-crud-action-dialog]')
  await expect(trigger).toBeVisible()
  async function cycle() {
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(dialog).toBeVisible()
    for (const key of ['Tab', 'Tab', 'Shift+Tab']) {
      await page.keyboard.press(key)
      assert.ok(await dialog.evaluate(el => el.contains(document.activeElement)), 'keyboard focus left action dialog')
    }
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(trigger).toBeFocused()
    await settle(page)
  }
  await cycle()
  const requests = []
  const track = r => {
    if (['xhr', 'fetch'].includes(r.resourceType()))
      requests.push({ method: r.method(), path: new URL(r.url()).pathname })
  }
  page.on('request', track)
  const cdp = await page.context().newCDPSession(page)
  try {
    const before = await listeners(cdp)
    for (let i = 0; i < 10; i++) await cycle()
    const after = await listeners(cdp)
    report.dialog = { warmup: 1, cycles: 10, before, after, requests }
    assert.deepEqual(after.persistentTargets, before.persistentTargets, 'persistent event listener counts')
    assert.ok(after.total <= before.total, 'live JS listeners grew from ' + before.total + ' to ' + after.total)
    assert.deepEqual(requests, [], 'background requests during keyboard dialog cycles')
  } finally {
    page.off('request', track)
    await cdp.detach()
  }
}

export async function runDesignPages({ page, run, folder, shell }) {
  const config = run.cases[shell]
  const context = page.context()
  const browser = context.browser()
  const output = path.join(folder, 'design-pages', shell)
  await mkdir(output, { recursive: true })
  const report = { shell, runId: run.runId, browser: browser.version(), pages: [] }
  try {
    await page.goto('/requests')
    const request = await firstLink(page, 'tbody a[href^="/requests/records/"]', config.url)
    await page.goto('/users')
    const user = await firstLink(page, 'tbody a[href^="/users/"][href*="/edit"]', config.url)
    await page.goto('/roles')
    const editRole = await firstLink(page, 'tbody a[href^="/roles/"][href*="/edit"]', config.url)
    const role = new URL(editRole, config.url).pathname.replace(/\/edit$/, '')
    const screens = [
      ['requests-list', '/requests', 390], ['requests-show', request, 768],
      ['users-list', '/users', 768], ['users-edit', user, 0], // Full smoke already captures this form.
      ['roles-show', role, 1440], ['roles-edit', editRole, 390],
    ]
    for (const width of [1440, 768, 390]) {
      const smallContext = width === 390 ? await browser.newContext({ baseURL: config.url, reducedMotion: 'reduce',
        storageState: await context.storageState(), viewport: { width, height: 844 }, hasTouch: true }) : null
      const view = smallContext ? await smallContext.newPage() : page
      await view.setViewportSize({ width, height: width === 390 ? 844 : width === 768 ? 900 : 1000 })
      try {
        for (const [name, url, captureWidth] of screens) {
          report.pages.push(await inspect(view, name, url, width, width === captureWidth, output))
        }
      } finally {
        await smallContext?.close()
      }
    }
    const products = await context.request.get('/products/data?status=published&limit=100')
    assert.equal(products.status(), 200)
    const items = (await products.json()).data.map(row => row.item)
    const published = items.find(row => row.name === 'Ocean reference product' && row.status === 'published') ||
      items.find(row => row.status === 'published')
    assert.ok(published, 'Need a published Product for this admin. Run design-reference.mjs on this retained stack first.')
    await dialogCycles(page, '/products/records/' + encodeURIComponent(published.id), report)
    console.log('PASS', shell, report.pages.length, 'page checks and ten keyboard-only action-dialog cycles')
  } finally {
    await writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2) + '\n')
  }
}

async function main() {
  const folder = path.resolve(process.argv[2])
  const shell = process.argv[3] || 'default'
  assert.ok(['default', 'topbar'].includes(shell))
  const run = JSON.parse(await readFile(path.join(folder, 'run.json'), 'utf8'))
  assert.equal(run.owner, 'goadmin-starter-smoke-v1')
  assert.match(run.runId, /^\d{8}t\d{6}z-[a-f0-9]{8}$/)
  const config = run.cases[shell]
  assert.equal(config.project, `goadmin-smoke-${run.runId}-${shell}`)
  assert.ok(['localhost', '127.0.0.1'].includes(new URL(config.url).hostname))
  const { email, password } = JSON.parse(await readFile(path.join(folder, shell + '.credentials.json'), 'utf8'))
  const browser = await chromium.launch()
  try {
    const context = await browser.newContext({ baseURL: config.url, reducedMotion: 'reduce', viewport: { width: 1440, height: 1000 } })
    const page = await context.newPage()
    await page.goto('/auth/login')
    await page.locator('input[name=email]').fill(email)
    await page.locator('input[name=password]').fill(password)
    await page.locator('form button[type=submit]').click()
    await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
    await runDesignPages({ page, run, folder, shell })
  } finally {
    await browser.close()
  }
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) await main()
