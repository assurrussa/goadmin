import assert from 'node:assert/strict'
import { luminance } from './paint.mjs'
import { permissionCheckbox } from './role-editor.mjs'

async function rgba(page, colors) {
  return page.evaluate(values => {
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 1
    const drawing = canvas.getContext('2d', { willReadFrequently: true })
    return values.map(value => {
      drawing.clearRect(0, 0, 1, 1)
      drawing.fillStyle = value
      drawing.fillRect(0, 0, 1, 1)
      return [...drawing.getImageData(0, 0, 1, 1).data]
    })
  }, colors)
}

function over(foreground, background) {
  const alpha = foreground[3] / 255
  return foreground.slice(0, 3).map((value, channel) =>
    value * alpha + background[channel] * (1 - alpha))
}

function contrast(foreground, background) {
  const a = luminance(over(foreground, background))
  const b = luminance(background)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

async function settlePaint(target) {
  await target.evaluate(async element => {
    await new Promise(resolve => requestAnimationFrame(resolve))
    await Promise.allSettled(element.getAnimations({ subtree: true }).map(animation =>
      animation.finished))
  })
}

export async function dialogCloseContrast(page, expect, preview) {
  const trigger = preview.getByRole('button', { name: /^(View product|Открыть карточку)$/ })
  await trigger.click()
  const dialog = page.getByRole('dialog')
  const close = dialog.locator('[data-ui="dialog"][data-part="close"]')
  await expect(close).toBeVisible()
  await page.mouse.move(0, 0)
  const controls = await dialog.getByRole('button').count()
  for (let index = 0; index < controls && !(await close.evaluate(node =>
    node === document.activeElement && node.matches(':focus-visible'))); index++) {
    await page.keyboard.press('Tab')
  }
  await expect(close).toBeFocused()
  await settlePaint(dialog)
  const paint = await close.evaluate(node => {
    const style = getComputedStyle(node)
    const dialog = node.closest('[role="dialog"]')
    return {
      focusVisible: node.matches(':focus-visible'),
      shadow: style.boxShadow,
      opacity: Number(style.opacity),
      ring: style.getPropertyValue('--tw-ring-color').trim(),
      offset: style.getPropertyValue('--tw-ring-offset-color').trim(),
      background: getComputedStyle(dialog).backgroundColor,
    }
  })
  assert.ok(paint.focusVisible && paint.shadow !== 'none' && paint.ring && paint.offset,
    'Keyboard focus on the dialog close button paints a ring')
  const [ring, offset, background] = await rgba(page, [paint.ring, paint.offset, paint.background])
  ring[3] *= paint.opacity
  offset[3] *= paint.opacity
  const outer = contrast(ring, background)
  const inner = contrast([...over(ring, background), 255], over(offset, background))
  assert.ok(Math.min(outer, inner) >= 3, `Dialog close focus contrast ${outer}/${inner}`)
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
}

export async function rolePermissionContrast(page, expect) {
  await page.goto('/roles/create')
  const key = 'roles:read'
  const checkbox = permissionCheckbox(page, key)
  const row = page.locator('label').filter({ has: page.getByText(key, { exact: true }) })
  const measure = async (selector, property) => {
    const colors = await row.evaluate((label, [selector, property]) => {
      const element = label.querySelector(selector)
      const layers = []
      for (let ancestor = element; ancestor; ancestor = ancestor.parentElement) {
        layers.push(getComputedStyle(ancestor).backgroundColor)
      }
      const foreground = getComputedStyle(element)[property]
      return [foreground, ...layers]
    }, [selector, property])
    const [foreground, ...layers] = await rgba(page, colors)
    const background = layers.reduceRight((color, layer) => over(layer, color), [255, 255, 255])
    return contrast(foreground, background)
  }
  await expect(checkbox).toHaveAttribute('aria-checked', 'false')
  const boundary = await measure('[role="checkbox"]', 'borderTopColor')
  assert.ok(boundary >= 3, `Unchecked role permission boundary contrast ${boundary}`)
  await checkbox.click()
  await expect(checkbox).toHaveAttribute('aria-checked', 'true')
  await settlePaint(row)
  const label = await measure('span.font-semibold', 'color')
  assert.ok(label >= 4.5, `Selected role permission text contrast ${label}`)
}
