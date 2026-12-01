// Exercise the browser consent, scoped writes and private delivery on a
// disposable starter started with SMOKE_DELEGATED_MCP=1 and KEEP=1.
import assert from 'node:assert/strict'
import { createHash, randomUUID } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { chromium, expect } from 'playwright/test'
import { connectMCP } from './mcp-client.mjs'

const delegatedPaths = ['/agent/draft-products', '/agent/products-edit-draft', '/agent/products-attach-image']
const privateTools = ['get_draft_product', 'edit_draft_product', 'get_draft_product_edit',
  'attach_draft_product_image', 'get_draft_product_image_attachment']

export async function withDraftClient(origin, binary, exercise) {
  const folder = await mkdtemp(path.join(tmpdir(), 'goadmin-draft-client-'))
  let client
  try {
    const config = path.join(folder, 'client.json')
    await writeFile(config, JSON.stringify({ version: 1, admin_url: origin, resource_paths: delegatedPaths }),
      { mode: 0o600 })
    client = await connectMCP(binary, ['-config', config])
    return await exercise(client)
  } finally {
    try { await client?.close() } finally { await rm(folder, { recursive: true, force: true }) }
  }
}

async function mcpResult(client, name, input, expectedErrors = []) {
  const reply = await client.callTool(name, input)
  assert.equal(reply.isError === true, expectedErrors.length > 0, name)
  const { $goadmin, ...data } = reply.structuredContent
  if (expectedErrors.length > 0) {
    assert.ok(expectedErrors.includes(data.error), `${name}: ${data.error}, expected ${expectedErrors.join(' or ')}`)
    return { ...data, routing: $goadmin }
  }
  return data
}

export async function draftProductMCP({ page, context: browserSession, config, ownedSQL, client }) {
  const origin = new URL(config.url).origin
  assert.ok(['localhost', '127.0.0.1'].includes(new URL(origin).hostname))
  assert.ok(config.modules.includes('product-image-mcp'))
  await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
  if (await page.locator('html').getAttribute('lang') !== 'en') {
    await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
    await page.getByRole('menuitemradio', { name: 'English', exact: true }).click()
  }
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
  const listed = async () => (await client.listTools()).tools.map(tool => tool.name).sort()
  const bootstrap = delegatedPaths.map(resource =>
    'goadmin_connect_' + createHash('sha256').update(resource).digest('hex').slice(0, 16),
  )
  assert.deepEqual(await listed(), [...bootstrap].sort(), 'private tools must be invisible before consent')
  // A repeated smoke run can use the same origin with a saved shift from an earlier server.
  const pairing = await mcpResult(client, bootstrap[0], {}, ['authorization_required', 'authorization_expired'])
  assert.equal(pairing.routing.next_action.kind, 'open_connection')
  assert.equal(pairing.verification_url, origin + '/agent-connections/shift')
  await page.goto(pairing.verification_url)
  await page.locator('input[name=code]').fill(pairing.code)
  await page.getByRole('button', { name: 'Verify code', exact: true }).click()
  for (const title of ['Read draft product text', 'Edit draft product text', 'Attach a draft image']) {
    const check = page.getByRole('checkbox', { name: new RegExp(title) })
    await expect(check).toBeVisible()
    await expect(check).not.toBeChecked()
    await check.click()
  }
  await expect(page.getByText('Permissions selected: 3', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Allow selected access', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Shift access granted.' })).toBeVisible()
  for (const name of bootstrap) await mcpResult(client, name, {})
  assert.deepEqual(await listed(), [...bootstrap, ...privateTools].sort())
  const record = await mcpResult(client, 'get_draft_product', { product_id: productID })
  const command = { request_id: randomUUID(), product_id: productID, revision: record.revision, name: 'Edited draft' }
  if (config.dropDraftReply) {
    const lost = await mcpResult(client, 'edit_draft_product', command, ['outcome_unknown'])
    assert.deepEqual(lost.routing.next_action, {
      kind: 'get_status', tool: 'get_draft_product_edit', request_id: command.request_id,
    })
  } else {
    // Recover the receipt by UUID without consuming the edit response.
    await client.callTool('edit_draft_product', command)
  }
  const receipt = await mcpResult(client, 'get_draft_product_edit', { request_id: command.request_id })
  assert.equal(receipt.request_id, command.request_id)
  assert.equal(receipt.status, 'succeeded')
  assert.deepEqual(await mcpResult(client, 'edit_draft_product', command), receipt)
  assert.equal(sql(`SELECT revision,name,description,stock FROM starter_products WHERE id=${productID}`),
    '2|Edited draft|Keep this description|7')
  assert.equal(sql(`SELECT count(*) FROM starter_product_events WHERE product_id='${productID}' AND action='updated'`), '1')

  const csrf = (await browserSession.cookies(origin)).find(cookie => cookie.name === 'csrf_token')
  assert.ok(csrf)
  const headers = { Origin: origin, Referer: origin + '/products', 'X-CSRF-Token': csrf.value, 'Tus-Resumable': '1.0.0' }
  const image = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAIAAAD8GO2jAAAAOklEQVR42mNQ8GonCdlNOUYSYhi1YNSCUQtGLRi1YEhY8HGfL0lIrjqdJDRqwagFoxaMWjBqwZCwAAAKLYVM3N38VwAAAABJRU5ErkJggg==',
    'base64',
  )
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
  const attachment = await mcpResult(client, 'attach_draft_product_image', {
    request_id: randomUUID(), product_id: productID, revision: '2', file_id: fileID,
  })
  assert.equal(attachment.status, 'succeeded')
  assert.equal(attachment.file_id, fileID)
  assert.equal(sql(`SELECT image_file_id,revision FROM starter_products WHERE id=${productID}`), fileID + '|3')
  const deletion = await browserSession.request.delete('/files/' + fileID + '?confirm=true', {
    headers: { ...headers, Accept: 'application/json' },
  })
  assert.equal(deletion.status(), 403, 'attached image deletion must be rejected')
  assert.equal((await browserSession.request.get(fileURL)).status(), 200)

  await page.goto(recordPath)
  const preview = page.locator('[data-crud-image="image"]')
  await expect(preview).toBeVisible()
  await expect(preview).toHaveAttribute('src', fileURL)
  await expect.poll(() => preview.evaluate(element => element.naturalWidth)).toBeGreaterThan(0)
  await page.getByRole('button', { name: 'Publish', exact: true }).click()
  const dialog = page.locator('.goadmin-confirmation-dialog')
  await expect(dialog).toContainText('Publish this product?')
  const [published] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname === recordPath + '/actions/publish' && res.request().method() === 'POST'),
    dialog.locator('[data-confirmation-accept]').click(),
  ])
  assert.equal(published.status(), 303)
  assert.equal(sql(`SELECT status,image_file_id,revision FROM starter_products WHERE id=${productID}`), 'published|' + fileID + '|4')
  await page.goto('/agent-connections')
  const editGrant = page.getByRole('region', { name: 'Edit draft product text', exact: true })
  const revoke = editGrant.getByRole('button', { name: 'Revoke', exact: true })
  await expect(revoke).toHaveCount(1)
  await revoke.click()
  await expect(revoke).toHaveCount(0)
  assert.deepEqual(await listed(), [...bootstrap, ...privateTools.filter(name =>
    name !== 'edit_draft_product' && name !== 'get_draft_product_edit')].sort())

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
    await withDraftClient(origin, path.join(runDir, 'goadmin-mcp'), client =>
      draftProductMCP({ page, context, config, ownedSQL, client }))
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
