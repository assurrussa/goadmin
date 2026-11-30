// Render candidate styles on the same working starter pages and fixture.
import assert from 'node:assert/strict'
import { mkdir, readFile } from 'node:fs/promises'
import path from 'node:path'
import { chromium, expect } from 'playwright/test'
import { selectTheme } from './appearance-controls.mjs'

const ocean = `
  :root {
    --color-background: #edf4fb;
    --color-surface: #f2f7fc;
    --color-border-primary: #d1dfed;
    --color-border-secondary: #e3edf7;
    --goadmin-default-canvas-image: linear-gradient(151deg, #e3eef9, transparent 57%);
    --goadmin-default-header-shadow: 0 1px 0 #183c6410;
    --radius-lg: 14px;
    --radius-xl: 16px;
  }
  :root:is(.dark, [data-theme-mode='dark']) {
    --color-background: #101925;
    --color-surface: #152234;
    --color-card: #18273a;
    --color-border-primary: #2b4158;
    --color-border-secondary: #23384f;
    --goadmin-default-canvas-image: linear-gradient(151deg, #162a42, transparent 57%);
  }
  [data-ui='admin-shell'] main h1 {
    font-size: clamp(1.625rem, 1.33rem + 1.2vw, 2.2rem);
    font-weight: 690;
    letter-spacing: -.044em;
    line-height: 1.12;
  }
  [data-ui='admin-shell'] main { padding-block: clamp(1.35rem, 2.1vw, 2rem); }
  [data-ui='datagrid'][data-part='header'] {
    border-bottom: 1px solid var(--color-border-primary);
    padding-bottom: .9rem;
  }
  [data-ui='admin-header'], #admin-sidebar {
    background-color: color-mix(in srgb, var(--color-card) 92%, var(--color-background));
  }
`

const professional = `
  :root {
    --color-background: #f3f3f2;
    --color-surface: #eaeae8;
    --color-border-primary: #d6d7d4;
    --color-border-secondary: #e3e4e1;
    --goadmin-default-canvas-image: none;
    --radius-md: 5px;
    --radius-lg: 6px;
    --radius-xl: 8px;
  }
  :root:is(.dark, [data-theme-mode='dark']) {
    --color-background: #191a19;
    --color-surface: #222422;
    --color-card: #252725;
    --color-border-primary: #383b37;
    --color-border-secondary: #30332f;
  }
  [data-ui='admin-shell'] main h1 {
    font-size: clamp(1.4rem, 1.3rem + .4vw, 1.65rem);
    font-weight: 680;
    letter-spacing: -.025em;
    line-height: 1.18;
  }
  [data-ui='datagrid'] thead { background: var(--color-surface); }
  [data-ui='admin-header'], #admin-sidebar { background-color: var(--color-surface); }
  @media (min-width: 1024px) and (pointer: fine) {
    [data-ui='admin-shell'] { --goadmin-sidebar-width: 13.25rem; }
    [data-ui='admin-shell'] main { padding-block: 1rem; }
    [data-ui='datagrid'][data-part='root'] > :not(:last-child) { margin-block-end: .85rem; }
  }
`

const [, , runDirectory, outputDirectory] = process.argv
assert.ok(runDirectory && outputDirectory, 'usage: design-concepts.mjs RUN_DIR OUTPUT_DIR')
const run = JSON.parse(await readFile(path.join(runDirectory, 'run.json'), 'utf8'))
assert.equal(run.owner, 'goadmin-starter-smoke-v1')
assert.equal(run.dirty, false, 'capture the checked-in baseline')
await mkdir(outputDirectory, { recursive: true })
const browser = await chromium.launch()
try {
  for (const shell of ['default', 'topbar']) {
    const { url } = run.cases[shell]
    assert.ok(['localhost', '127.0.0.1'].includes(new URL(url).hostname))
    const credentials = JSON.parse(await readFile(path.join(runDirectory, shell + '.credentials.json'), 'utf8'))
    const context = await browser.newContext({ baseURL: url, reducedMotion: 'reduce' })
    try {
      const page = await context.newPage()
      await page.goto('/auth/login')
      await page.locator('input[name=email]').fill(credentials.email)
      await page.locator('input[name=password]').fill(credentials.password)
      await page.locator('form button[type=submit]').click()
      await expect(page.locator('[data-profile-menu-trigger]')).toBeVisible()
      await page.getByRole('button', { name: /^(Язык|Language)$/ }).click()
      await page.getByRole('menuitemradio', { name: 'English', exact: true }).click()
      await expect(page.locator('html')).toHaveAttribute('lang', 'en')
      await page.goto('/products')
      const detailLink = page.locator('tbody a[href^="/products/records/"]').first()
      await expect(detailLink).toBeVisible()
      const detail = (await detailLink.getAttribute('href')).split('?')[0]
      await page.goto('/roles')
      const roleLink = page.locator('tbody a[href^="/roles/"][href*="/edit"]').first()
      await expect(roleLink).toBeVisible()
      const role = await roleLink.getAttribute('href')
      const screens = [
        ['dashboard', '/'], ['products', '/products'], ['product-edit', detail + '/edit'],
        ['roles', role], ['branding', '/auth/profile/settings#branding'],
        ['connections', '/agent-connections'], ['consent', '/agent-connections/shift'],
      ]
      for (const [theme, width, height] of [['light', 1440, 920], ['dark', 390, 844]]) {
        await page.setViewportSize({ width, height })
        await selectTheme(page, expect, theme)
        for (const [screen, route] of screens) {
          const response = await page.goto(route)
          assert.equal(response.status(), 200, route)
          await expect(page.locator('main, h1, form').first()).toBeVisible()
          if (screen === 'products') await expect(detailLink).toBeVisible()
          if (screen === 'branding') await expect(page.locator('[data-part="branding-preview"]').first()).toBeVisible()
          for (const [concept, css] of [['current', ''], ['ocean', ocean], ['professional', professional]]) {
            const style = css ? await page.addStyleTag({ content: css }) : null
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1),
              [shell, theme, screen, concept].join('/'))
            await page.screenshot({ path: path.join(outputDirectory, [shell, theme, screen, concept].join('-') + '.png') })
            await style?.evaluate(element => element.remove())
          }
        }
      }
    } finally {
      await context.close()
    }
  }
} finally {
  await browser.close()
}
