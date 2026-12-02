import assert from 'node:assert/strict'

export async function recordSearchAcceptance({ page, config, ownedSQL, expect }) {
  const id = ownedSQL(config, `
    WITH fixtures AS (
      INSERT INTO starter_products (owner_admin_id,name,description,stock,active,available,status)
      SELECT id,'Search %_ owned','',0,true,'','draft'
      FROM (SELECT min(id) AS id FROM administrations) owner
      UNION ALL
      SELECT id,'Search %_ foreign','',0,true,'','draft'
      FROM (SELECT max(id) AS id FROM administrations) other
      RETURNING id,name
    ) SELECT id FROM fixtures WHERE name = 'Search %_ owned'
  `)
  assert.match(id, /^\d+$/)

  const dialog = page.locator('[data-quick-navigation]')
  const input = dialog.getByRole('combobox')
  async function findProduct() {
    await page.locator('[data-quick-navigation-trigger]').click()
    const [response] = await Promise.all([
      page.waitForResponse((value) =>
        new URL(value.url()).pathname === '/auth/navigation/search' && value.request().method() === 'POST'),
      input.fill('Search %_'),
    ])
    assert.equal(response.status(), 200)
    assert.equal(new URL(response.url()).search, '')
    const payload = await response.json()
    assert.equal(payload.partial, false)
    assert.deepEqual(payload.groups.flatMap((group) => group.items.map((item) => item.title)), ['Search %_ owned'])
    await expect(dialog.getByRole('option')).toHaveText(/Search %_ owned/)
    await expect(input).toBeFocused()
    return payload.groups[0].items[0].href
  }

  try {
    const href = await findProduct()
    assert.equal(href, `/products/records/${id}`)
    await input.press('Enter')
    await expect(page).toHaveURL(new URL(href, config.url).href)
    await expect(dialog).toHaveCount(0)

    await findProduct()
    ownedSQL(config, `DELETE FROM starter_products WHERE id = ${id}`)
    await input.press('Enter')
    await expect(page).toHaveURL(new URL('/products', config.url).href)
    await expect(page.getByRole('alert').filter({ hasText: /Record not found|Запись не найдена/ })).toBeVisible()
    await expect(dialog).toHaveCount(0)

    const removed = await page.request.get(href, { maxRedirects: 0 })
    assert.equal(removed.status(), 404, 'a direct request to the deleted card remains not found')
  } finally {
    ownedSQL(config, "DELETE FROM starter_products WHERE name IN ('Search %_ owned', 'Search %_ foreign')")
  }
}
