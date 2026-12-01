export async function reportNavigationAcceptance({ page, context, expect }) {
  const report = '/navigation-report'
  const detail = report + '/detail'
  const month = report + '?period=month'
  const week = report + '?period=week'
  const originalURL = page.url()
  const other = await context.newPage()
  try {
    await page.goto(month)
    await expect(page.getByText('Period: month')).toBeVisible()
    const detailLink = page.getByRole('link', { name: 'Activity detail', exact: true })
    const href = detail + '?' + new URLSearchParams({ returnTo: month })
    await expect(detailLink).toHaveAttribute('href', href)
    await other.goto(href)
    await expect(other.getByRole('heading', { name: 'Activity detail' })).toBeVisible()
    await other.reload()
    await expect(other.getByRole('link', { name: 'Back to activity report' })).toHaveAttribute('href', month)
    await page.getByRole('link', { name: 'Week', exact: true }).click()
    await expect(page.getByText('Period: week')).toBeVisible()
    await detailLink.click()
    const breadcrumb = page.locator(`nav[aria-label] a[href="${week}"]`)
    await expect(breadcrumb).toBeVisible()
    await breadcrumb.click()
    await expect(page.getByText('Period: week')).toBeVisible()
    await page.goBack()
    await expect(page.getByRole('heading', { name: 'Activity detail' })).toBeVisible()
    await expect(breadcrumb).toBeVisible()
    await page.goForward()
    await expect(page.getByText('Period: week')).toBeVisible()
    await other.getByRole('link', { name: 'Back to activity report' }).click()
    await expect(other.getByText('Period: month')).toBeVisible()

    const repeated = new URLSearchParams([['returnTo', month], ['returnTo', week]])
    for (const direct of [detail, detail + '?returnTo=%2Fproducts', detail + '?' + repeated]) {
      await other.goto(direct)
      await expect(other.getByRole('link', { name: 'Back to activity report' })).toHaveAttribute('href', report)
    }
  } finally {
    await other.close()
    await page.goto(originalURL)
  }
}
