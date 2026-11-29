// Exercise the two real server binaries on the candidate smoke database.
// Usage: node branding-rollback.mjs <retained candidate run> <retained v0.33.0 run>
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { chromium, expect } from 'playwright/test'

async function ownedRun(folder) {
  const run = JSON.parse(await readFile(path.join(path.resolve(folder), 'run.json'), 'utf8'))
  assert.equal(run.owner, 'goadmin-starter-smoke-v1')
  assert.match(run.runId, /^\d{8}t\d{6}z-[a-f0-9]{8}$/)
  const host = run.cases.default
  assert.equal(host.project, 'goadmin-smoke-' + run.runId + '-default')
  assert.equal(new URL(host.url).hostname, 'localhost')
  return { run, host }
}
const folder = path.resolve(process.argv[2])
const { run, host } = await ownedRun(folder)
const baseline = await ownedRun(process.argv[3])
assert.equal(baseline.run.revision, 'cba6955982c12ba43b92eb7d00b938eb105e08a3')
assert.notEqual(run.runId, baseline.run.runId)
const override = path.join(folder, 'rollback.compose.json')
await writeFile(override, JSON.stringify({ services: { admin: {
  image: baseline.host.project + ':source',
  environment: { ADMIN_MODULES: 'access,users,products,requests', STARTER_MIGRATE: '0' },
} } }), { mode: 0o600 })
async function switchServer(old) {
  execFileSync('docker', ['compose', '--env-file', host.env, '-p', host.project, '-f', host.compose,
    ...(old ? ['-f', override] : []), 'up', '--no-build', '--no-deps', '--force-recreate', '-d', 'admin'], { stdio: 'pipe' })
  await expect.poll(async () => {
    try { return (await fetch(host.url + '/healthz')).status } catch { return 0 }
  }, { timeout: 90000 }).toBe(204)
}
const credentials = JSON.parse(await readFile(path.join(folder, 'default.credentials.json'), 'utf8'))
const browser = await chromium.launch()
const context = await browser.newContext({ baseURL: host.url })
const page = await context.newPage()
async function load() {
  const response = await context.request.get('/auth/branding', { maxRedirects: 0 })
  assert.equal(response.status(), 200)
  return response.json()
}
async function put(data) {
  const csrf = (await context.cookies(host.url)).find(cookie => cookie.name === 'csrf_token')
  assert.ok(csrf)
  const response = await context.request.put('/auth/branding', { data, maxRedirects: 0,
    headers: { Accept: 'application/json', Origin: host.url, Referer: host.url + '/auth/profile/settings',
      'X-CSRF-Token': csrf.value } })
  assert.equal(response.status(), 200)
}
try {
  await page.goto('/auth/login')
  await page.locator('input[name=email]').fill(credentials.email)
  await page.locator('input[name=password]').fill(credentials.password)
  await page.locator('form button[type=submit]').click()
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
  const linkColor = { light: '#842040', dark: '#D2EFEC' }
  const canvasBackground = { light: { mode: 'solid', color: '#FAF1E1', colorEnd: '' },
    dark: { mode: 'inherit', color: '', colorEnd: '' } }
  const getVersion = async () => (await load()).version
  await put({ version: await getVersion(), name: 'Candidate fixture', linkColor, canvasBackground })
  for (const reset of [false, true]) {
    try {
      await switchServer(true)
      const old = await load()
      assert.ok(!Object.hasOwn(old.payload, 'linkColor'))
      await put({ version: old.version, ...(reset ? { reset: true } : { name: 'Legacy edit' }) })
    } finally { await switchServer(false) }
    const current = await load()
    assert.equal(current.payload.name, reset ? '' : 'Legacy edit')
    assert.deepEqual(current.payload.linkColor, linkColor)
    assert.deepEqual(current.payload.canvasBackground, canvasBackground)
  }
  await put({ version: await getVersion(), reset: true })
  console.log('PASS v0.33.0 PUT and reset preserve candidate link and canvas columns')
} finally { await browser.close() }
