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

export async function confirmedReviewAcceptance({ page, config, folder, name, ownedSQL, expect }) {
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
        await page.getByRole('button', { name: example.confirm, exact: true }).click()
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
