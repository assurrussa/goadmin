// Capture a disposable, completed KEEP=1 starter-smoke installation. The
// credentials and browser state never leave the private run directory.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { chromium, expect } from 'playwright/test'
import { selectTheme } from './appearance-controls.mjs'
import { runDesignPages } from './design-pages.mjs'

const folder = path.resolve(process.argv[2])
const run = JSON.parse(await readFile(path.join(folder, 'run.json'), 'utf8'))
assert.equal(run.owner, 'goadmin-starter-smoke-v1')
assert.match(run.runId, /^\d{8}t\d{6}z-[a-f0-9]{8}$/)
const layout = process.argv[3] || 'default'
assert.ok(['default', 'topbar'].includes(layout))
const withPages = process.argv[4] === '--with-pages'
assert.ok(process.argv.length === 4 || process.argv.length === 3 || (process.argv.length === 5 && withPages),
  'usage: design-reference.mjs RUN_DIR [default|topbar [--with-pages]]')
const config = run.cases[layout]
assert.equal(config.project, `goadmin-smoke-${run.runId}-${layout}`)
assert.ok(['localhost', '127.0.0.1'].includes(new URL(config.url).hostname))
const credentials = JSON.parse(await readFile(path.join(folder, layout + '.credentials.json'), 'utf8'))
const out = path.join(folder, 'design-reference', layout)
await mkdir(out, { recursive: true })
const browser = await chromium.launch({ headless: true })
const context = await browser.newContext({ baseURL: config.url, locale: 'en-GB', timezoneId: 'UTC',
  colorScheme: 'light', reducedMotion: 'reduce', viewport: { width: 1440, height: 1000 } })
const page = await context.newPage()
const fixture = 'Ocean reference product'
const report = { revision: run.revision, layout, browser: browser.version(), locale: 'en',
  date: new Date().toISOString(), milliseconds: {}, gzipBytes: {}, viewports: [] }
const settle = () => page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))))
const samples = new Map()
async function timed(name, action) {
  const start = performance.now()
  await action()
  await settle()
  const group = samples.get(name) || []
  group.push(Math.round(performance.now() - start))
  samples.set(name, group)
}
async function shot(name) {
  await settle()
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), name)
  await page.screenshot({ path: path.join(out, name + '.png'), animations: 'disabled' })
}
try {
  await page.goto('/auth/login')
  await page.locator('input[name=email]').fill(credentials.email)
  await page.locator('input[name=password]').fill(credentials.password)
  await page.locator('form button[type=submit]').click()
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
  await page.goto('/auth/profile')
  const actor = await page.locator('#app').evaluate(el => JSON.parse(el.dataset.page).props.authuser.idExact)
  assert.match(actor, /^[1-9]\d*$/)
  // Use a private fixture name and scope even when this command is rerun.
  const sql = command => execFileSync('docker', ['compose', '--env-file', config.env, '-p', config.project,
    '-f', config.compose, 'exec', '-T', 'postgres', 'psql', '-XAtq', '-v', 'ON_ERROR_STOP=1',
    '-U', 'smoke', '-d', 'smoke', '-c', command], { encoding: 'utf8' }).trim()
  const id = sql(`SELECT id FROM starter_products WHERE owner_admin_id=${actor} AND name='${fixture}' ORDER BY id LIMIT 1`) ||
    sql(`INSERT INTO starter_products(owner_admin_id,name,description,stock,active,available,status)
         VALUES(${actor},'${fixture}','Reference inventory record',12,true,'','published') RETURNING id`)
  assert.match(id, /^[1-9]\d*$/)
  const record = '/products/records/' + id
  await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
  await page.getByRole('menuitemradio', { name: 'English', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  // Collect assets actually requested for the four reference pages.
  const assets = new Map()
  page.on('response', res => {
    const url = new URL(res.url())
    if (url.origin !== config.url || !/\.(js|css)$/.test(url.pathname) || assets.has(url.pathname) || res.status() !== 200) return
    assets.set(url.pathname, res.body().then(data => gzipSync(data).length))
  })
  const name = page.locator('input[name=name]')
  const dialog = page.locator('[data-crud-action-dialog]')
  const open = page.getByRole('button', { name: 'Unpublish', exact: true })
  for (const [width, height, theme] of [[1440, 1000, 'light'], [768, 900, 'dark'], [390, 844, 'dark']]) {
    await page.setViewportSize({ width, height })
    await selectTheme(page, expect, theme)
    await page.goto('/products?search=' + encodeURIComponent(fixture))
    await expect(page.getByText(fixture, { exact: true }).first()).toBeVisible()
    await shot(width + '-list')
    await page.goto(record)
    await expect(open).toBeVisible()
    await shot(width + '-detail')
    await open.click()
    await expect(dialog).toBeVisible()
    await shot(width + '-action')
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await open.focus()
    await page.goto(record + '/edit')
    await expect(name).toHaveValue(fixture)
    await shot(width + '-edit')
    await page.goto('/auth/profile/settings#branding')
    await expect(page.locator('[data-part=branding-preview]').first()).toBeVisible()
    await shot(width + '-branding')
    report.viewports.push({ width, height, theme })
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
  await selectTheme(page, expect, 'light')
  for (let i = 0; i < 10; i++) {
    await page.goto(record)
    await expect(open).toBeVisible()
    await timed('openDialog', async () => { await open.click(); await expect(dialog).toBeVisible() })
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await timed('openForm', async () => {
      await page.locator(`a[href^="${record}/edit"]`).first().click()
      await expect(name).toHaveValue(fixture)
    })
    await timed('input', async () => { await name.fill(fixture + ' edit'); await expect(name).toHaveValue(fixture + ' edit') })
    await name.fill(fixture)
    await timed('changeTheme', () => selectTheme(page, expect, i % 2 ? 'light' : 'dark'))
  }
  for (const [name, values] of samples) {
    values.sort((a, b) => a - b)
    report.milliseconds[name] = { n: values.length, min: values[0],
      median: (values[4] + values[5]) / 2, max: values.at(-1) }
  }
  for (const [name, size] of assets) {
    const kind = path.extname(name).slice(1)
    report.gzipBytes[kind] = (report.gzipBytes[kind] || 0) + await size
  }
  await writeFile(path.join(out, 'measurements.json'), JSON.stringify(report, null, 2) + '\n')
  console.log(out, report.milliseconds, report.gzipBytes)
  if (withPages) {
    const companion = await context.newPage()
    await runDesignPages({ page: companion, run, folder, shell: layout })
  }
} finally {
  await browser.close()
}
