import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import path from 'node:path'
import { selectTheme } from './appearance-controls.mjs'
import { connectMCP } from './mcp-client.mjs'

async function call(client, tool, input, error) {
  const reply = await client.callTool(tool, input)
  assert.equal(Boolean(reply.isError), Boolean(error), tool)
  if (error) assert.equal(reply.structuredContent.error, error, tool)
  return reply.structuredContent
}

export async function issuedAccessDiagnosisAcceptance({ page, expect }) {
  await page.goto('/agent-connections/access')
  if (await page.locator('html').getAttribute('lang') !== 'en') {
    await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
    await page.getByRole('menuitemradio', { name: 'English', exact: true }).click()
  }
  await expect(page.getByRole('heading', { name: 'Check operation access' })).toBeVisible()
  const select = name => page.locator('label').filter({
    has: page.getByText(name, { exact: true }),
  }).locator('select')
  await select('Connection type').selectOption('shift')
  await expect(select('Connection').locator('option')).toHaveCount(1)
  const operation = select('Operation').getByRole('option', { name: /Attach a draft image/ })
  await select('Operation').selectOption(await operation.getAttribute('value'))
  await page.getByRole('button', { name: 'Check access', exact: true }).click()
  const result = page.getByRole('status').filter({ hasText: 'No active connection found.' })
  const connect = result.getByRole('link', { name: /Enter a new shift connection code/ })
  await expect(connect).toHaveAttribute('href', '/agent-connections/shift')
}

async function recoverReview({ page, url, approve, expect, expectTransportFailure }) {
  let decisions = 0
  let failedLookups = 0
  const routeReview = async (route) => {
    if (route.request().method() === 'POST') {
      decisions++
      const committed = await route.fetch()
      assert.equal(committed.status(), 200)
      await route.abort('failed')
    } else if (failedLookups === 0) {
      failedLookups++
      await route.fulfill({ status: 503, json: { error: 'temporarily_unavailable' } })
    } else {
      await route.continue()
    }
  }
  expectTransportFailure(url)
  await page.route(url, routeReview)
  try {
    await approve.click()
    await expect(page.getByRole('alert')).toContainText('The result is unknown.')
    const check = page.getByRole('link', { name: 'Check result', exact: true })
    await expect(check).toHaveAttribute('href', new URL(url).pathname)
    await check.click()
    await expect(page.getByRole('alert')).toContainText('Could not check the result.')
    await expect(approve).toHaveCount(0)
    await check.click()
    await expect(page.getByRole('status').filter({ hasText: 'Action completed.' })).toBeVisible()
    assert.equal(decisions, 1)
    assert.equal(failedLookups, 1)
  } finally {
    await page.unroute(url, routeReview)
    expectTransportFailure('')
  }
}

export async function confirmedReviewAcceptance({ page, config, folder, name, ownedSQL, expect, expectTransportFailure }) {
  const origin = new URL(config.url).origin
  assert.ok(['localhost', '127.0.0.1'].includes(new URL(origin).hostname))
  await page.goto('/auth/profile')
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  const owner = await page.locator('#app').evaluate(root => JSON.parse(root.dataset.page).props.authuser.idExact)
  assert.match(owner, /^[1-9]\d*$/)
  const sql = statement => ownedSQL(config, statement)
  const product = sql(`WITH inserted AS (
    INSERT INTO starter_products(owner_admin_id,name,description,stock,active,available,status)
    VALUES(${owner},'Published review fixture','',0,true,'','published') RETURNING id
  ) SELECT id FROM inserted`)
  const request = sql(`WITH inserted AS (
    INSERT INTO starter_requests(subject) VALUES('Archive access fixture') RETURNING id
  ) SELECT id FROM inserted`)
  assert.match(product, /^[1-9]\d*$/)
  assert.match(request, /^[1-9]\d*$/)
  const examples = [
    { resource: 'product-unpublish', propose: 'propose_unpublish', status: 'get_unpublish_request',
      input: { product_id: product, reason: 'Incorrect price' }, confirm: 'Unpublish', old: 'Published', next: 'Draft' },
    { resource: 'request-approve', propose: 'propose_request_approval', status: 'get_request_approval',
      input: { record_id: request }, confirm: 'Approve request', old: 'Pending', next: 'Approved' },
  ]
  const originalViewport = page.viewportSize()
  try {
    for (const example of examples) {
      const resource = '/agent/' + example.resource
      const client = await connectMCP(path.join(folder, 'goadmin-mcp'), ['-admin-url', origin, '-resource-path', resource])
      try {
        const identity = { request_id: randomUUID() }
        const pairing = await call(client, example.status, identity, 'authorization_required')
        assert.equal(pairing.verification_url, origin + resource + '/connect')
        await page.goto(pairing.verification_url)
        await page.locator('input[name=code]').fill(pairing.code)
        await page.getByRole('button', { name: 'Connect', exact: true }).click()
        await expect(page.getByText('Return to your MCP client and repeat the request.')).toBeVisible()
        const proposal = await call(client, example.propose, { ...identity, ...example.input })
        assert.equal(new URL(proposal.review_url).origin, origin)
        await page.goto(proposal.review_url)
        for (const [theme, width] of [['light', 1440], ['dark', 390]]) {
          await page.setViewportSize({ width, height: 900 })
          await selectTheme(page, expect, theme)
          await expect(page.locator('html')).toHaveAttribute('data-theme-mode', theme)
          await expect(page.getByText(example.old, { exact: true })).toBeVisible()
          await expect(page.getByText(example.next, { exact: true })).toBeVisible()
          assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1))
          await page.getByRole('button', { name: example.confirm, exact: true }).focus()
          await page.keyboard.press('Tab')
          await expect(page.getByRole('button', { name: 'Decline proposal', exact: true })).toBeFocused()
          await page.screenshot({ path: path.join(folder, `${name}-${example.resource}-${theme}.png`) })
        }
        const approve = page.getByRole('button', { name: example.confirm, exact: true })
        if (example.resource === 'request-approve') {
          await recoverReview({ page, url: proposal.review_url, approve, expect, expectTransportFailure })
        } else {
          await approve.click()
        }
        await expect(page.getByRole('status').filter({ hasText: 'Action completed.' })).toBeVisible()
        assert.equal((await call(client, example.status, identity)).status, 'succeeded')
      } finally {
        await client.close()
      }
    }
    assert.equal(sql(`SELECT status FROM starter_products WHERE id=${product}`), 'draft')
    assert.equal(sql(`SELECT status FROM starter_request_decisions WHERE request_id=${request}`), 'approved')
  } finally {
    if (originalViewport) await page.setViewportSize(originalViewport)
  }
}
