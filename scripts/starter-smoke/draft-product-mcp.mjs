// Exercise the browser consent, scoped writes and private delivery on a
// disposable starter started with SMOKE_DELEGATED_MCP=1 and KEEP=1.
import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync, randomUUID, sign } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { chromium, expect } from 'playwright/test'

export async function draftProductMCP({ page, context: browserSession, config, ownedSQL }) {
  const origin = new URL(config.url).origin
  assert.ok(['localhost', '127.0.0.1'].includes(new URL(origin).hostname))
  assert.ok(config.modules.includes('product-image-mcp'))
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
  await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
  await page.getByRole('menuitemradio', { name: 'English', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await page.goto('/products/create')
  await page.locator('[name=name]').fill('Draft smoke ' + randomUUID())
  await page.locator('[name=description]').fill('Keep this description')
  await page.locator('[name=stock]').fill('7')
  const [saved] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname === '/products' && res.request().method() === 'POST'),
    page.getByRole('button', { name: 'Save', exact: true }).click(),
  ])
  assert.equal(saved.status(), 303)
  await expect(page).toHaveURL(/\/products\/records\/\d+\/edit(?:\?.*)?$/)
  const recordPath = new URL(page.url()).pathname.replace(/\/edit$/, '')
  const productID = recordPath.split('/').at(-1)
  assert.match(productID, /^[1-9]\d*$/)
  const sql = stmt => ownedSQL(config, stmt)
  const request = async (route, data, token, status = 200) => {
    const res = await fetch(origin + route, {
      method: 'POST', headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: 'Bearer ' + token } : {}) },
      body: JSON.stringify(data),
    })
    assert.equal(res.status, status, route)
    return res.json()
  }
  const [read, edit, attach] = ['/agent/draft-products', '/agent/products-edit-draft', '/agent/products-attach-image']
  const device = '/agent-connections/shift/device'
  const initial = await request(edit + '/describe', {})
  assert.equal(initial.protected, true)
  assert.equal(initial.action, undefined)
  assert.equal((await request(read + '/describe', {})).protected, true)
  const { publicKey, privateKey } = generateKeyPairSync('ed25519')
  const pairing = await request(device + '/pair', {
    paths: [read, edit, attach], public_key: publicKey.export({ format: 'jwk' }).x,
  })
  await page.goto(pairing.verification_url)
  await page.locator('input[name=code]').fill(pairing.code)
  await page.getByRole('button', { name: /^(Verify code|Проверить код)$/ }).click()
  const readCheck = page.getByRole('checkbox', { name: /Read draft product text/ })
  await expect(readCheck).toBeVisible()
  if (!await readCheck.isChecked()) await readCheck.click()
  for (const title of ['Edit draft product text', 'Attach a draft image']) {
    const check = page.getByRole('checkbox', { name: new RegExp(title) })
    await expect(check).not.toBeChecked()
    await check.click()
  }
  await page.getByRole('button', { name: /^(Allow selected access|Разрешить выбранные доступы)$/ }).click()
  await expect.poll(async () => {
    const res = await fetch(origin + device + '/token', { method: 'POST',
      headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ device_secret: pairing.device_secret }) })
    if (res.status !== 200) return false
    await res.text()
    return true
  }).toBe(true)
  const shift = await request(device + '/token', { device_secret: pairing.device_secret })
  assert.deepEqual([...shift.paths].sort(), [read, edit, attach].sort())
  const renew = async resource => {
    const bind = { shift_id: shift.shift_id, path: resource }
    const { challenge } = await request(device + '/challenge', bind)
    const proof = Buffer.from(['goadmin-mcp-shift-renew-v1', origin, shift.shift_id, resource, challenge].join('\n'))
    return (await request(device + '/renew', {
      ...bind, challenge, signature: sign(null, proof, privateKey).toString('base64url'),
    })).access_token
  }
  const editToken = await renew(edit)
  const readToken = await renew(read)
  const attachToken = await renew(attach)
  assert.equal((await request(edit + '/describe', {}, editToken)).action.policy, 'delegated')
  const record = await request(read + '/get', { product_id: productID }, readToken)
  const command = { request_id: randomUUID(), product_id: productID, revision: record.revision, name: 'Edited draft' }
  const receipt = await request(edit + '/execute', command, editToken)
  assert.equal(receipt.status, 'succeeded')
  assert.deepEqual(await request(edit + '/execute', command, editToken), receipt)
  assert.deepEqual(await request(edit + '/status', { request_id: command.request_id }, editToken), receipt)
  assert.equal(sql(`SELECT revision,name,description,stock FROM starter_products WHERE id=${productID}`),
    '2|Edited draft|Keep this description|7')

  const csrf = (await browserSession.cookies(origin)).find(cookie => cookie.name === 'csrf_token')
  assert.ok(csrf)
  const headers = { Origin: origin, Referer: origin + '/products', 'X-CSRF-Token': csrf.value, 'Tus-Resumable': '1.0.0' }
  const image = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mP8/x8AAwMCAO+aGF0AAAAASUVORK5CYII=', 'base64')
  const createUpload = (length, contextName) => {
    const metadata = Object.entries({ filename: 'goadmin-smoke.png', context: contextName,
      file_type: 'image', entity_type: 'starter_product', entity_id: productID })
      .map(([key, value]) => key + ' ' + Buffer.from(value).toString('base64')).join(',')
    return browserSession.request.post('/files/tus', { headers: {
      ...headers, 'Upload-Length': String(length), 'Upload-Metadata': metadata,
    } })
  }
  assert.equal((await createUpload(image.length, 'default')).status(), 403)
  assert.equal((await createUpload(5 * 1024 * 1024 + 1, 'starter_product')).status(), 413)
  const created = await createUpload(image.length, 'starter_product')
  assert.equal(created.status(), 201, 'TUS creation ' + await created.text())
  const upload = new URL(created.headers().location, origin)
  assert.equal(upload.origin, origin)
  const firstChunk = image.subarray(0, 16)
  const partial = await browserSession.request.patch(upload.href, { headers: {
    ...headers, 'Content-Type': 'application/offset+octet-stream', 'Upload-Offset': '0',
  }, data: firstChunk })
  assert.equal(partial.status(), 204)
  const offset = await browserSession.request.head(upload.href, { headers })
  assert.equal(offset.headers()['upload-offset'], String(firstChunk.length))
  const written = await browserSession.request.patch(upload.href, { headers: {
    ...headers, 'Content-Type': 'application/offset+octet-stream',
    'Upload-Offset': String(firstChunk.length),
  }, data: image.subarray(firstChunk.length) })
  assert.equal(written.status(), 204, 'TUS PATCH ' + await written.text())
  const completed = await browserSession.request.post(upload.href + '/complete', { headers })
  assert.equal(completed.status(), 202, 'TUS completion ' + await completed.text())
  const fileID = String((await completed.json()).file.id)
  assert.match(fileID, /^[1-9]\d*$/)
  const repeated = await browserSession.request.post(upload.href + '/complete', { headers })
  assert.equal(repeated.status(), 202)
  assert.equal(String((await repeated.json()).file.id), fileID)
  const filePath = () => sql(`SELECT folder_path || '/' || filename FROM files
    WHERE id=${fileID} AND folder_path LIKE 'media/v1/%'`)
  await expect.poll(filePath, { timeout: 20_000 }).toMatch(/^media\/v1\//)
  const fileURL = '/uploads/' + filePath()
  const denied = await fetch(origin + fileURL, { redirect: 'manual' })
  if ([301, 302, 303, 307, 308].includes(denied.status)) {
    assert.equal(new URL(denied.headers.get('location'), origin).pathname, '/auth/login')
  } else {
    assert.ok([401, 403, 404].includes(denied.status), 'anonymous file request was rejected')
  }
  const fetched = await browserSession.request.get(fileURL)
  assert.equal(fetched.status(), 200)
  const hash = bytes => createHash('sha256').update(bytes).digest('hex')
  assert.equal(hash(await fetched.body()), hash(image))
  const attachment = await request(attach + '/execute', {
    request_id: randomUUID(), product_id: productID, revision: '2', file_id: fileID,
  }, attachToken)
  assert.equal(attachment.status, 'succeeded')
  assert.equal(attachment.file_id, fileID)
  assert.equal(sql(`SELECT image_file_id,revision FROM starter_products WHERE id=${productID}`), fileID + '|3')
  const deletion = await browserSession.request.delete('/files/' + fileID + '?confirm=true', {
    headers: { ...headers, Accept: 'application/json' },
  })
  assert.equal(deletion.status(), 403, 'attached image deletion must be rejected')
  assert.equal((await browserSession.request.get(fileURL)).status(), 200)

  await page.goto(recordPath)
  await page.getByRole('button', { name: 'Publish', exact: true }).click()
  const dialog = page.locator('.goadmin-confirmation-dialog')
  await expect(dialog).toContainText('Publish this product?')
  const [published] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname === recordPath + '/actions/publish' && res.request().method() === 'POST'),
    dialog.locator('[data-confirmation-accept]').click(),
  ])
  assert.equal(published.status(), 303)
  assert.equal(sql(`SELECT status,image_file_id,revision FROM starter_products WHERE id=${productID}`), 'published|' + fileID + '|4')
}

async function standalone() {
  const [, , runDir, shell = 'default'] = process.argv
  assert.ok(runDir && ['default', 'topbar'].includes(shell))
  const run = JSON.parse(await readFile(path.join(runDir, 'run.json'), 'utf8'))
  const config = run.cases[shell]
  assert.equal(run.owner, 'goadmin-starter-smoke-v1')
  assert.equal(config.project, ['goadmin-smoke', run.runId, shell].join('-'))
  const origin = new URL(config.url).origin
  assert.ok(['localhost', '127.0.0.1'].includes(new URL(origin).hostname))
  const credentials = JSON.parse(await readFile(path.join(runDir, shell + '.credentials.json'), 'utf8'))
  const browser = await chromium.launch()
  try {
    const context = await browser.newContext({ baseURL: origin })
    const page = await context.newPage()
    await page.goto('/auth/login')
    await page.locator('input[name="email"]').fill(credentials.email)
    await page.locator('input[name="password"]').fill(credentials.password)
    await page.locator('form button[type=submit]').click()
    const ownedSQL = (config, stmt) => execFileSync('docker', [
      'compose', '--env-file', config.env, '-p', config.project, '-f', config.compose,
      'exec', '-T', 'postgres', 'psql', '-XAtq', '-v', 'ON_ERROR_STOP=1', '-U', 'smoke', '-d', 'smoke', '-c', stmt,
    ], { encoding: 'utf8' }).trim()
    await draftProductMCP({ page, context, config, ownedSQL })
    console.log('PASS', shell, 'UI draft and publish, explicit consent, replay, scoped TUS, private delivery and protected attachment')
  } catch (error) {
    throw new Error(String(error?.stack ?? error).replaceAll(credentials.password, '[REDACTED]'))
  } finally {
    await browser.close()
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  await standalone()
}
