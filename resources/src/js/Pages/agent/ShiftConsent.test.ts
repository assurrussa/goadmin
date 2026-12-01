import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import { applyLocale } from '@/i18n'
import ShiftConsent from './ShiftConsent.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

const endpoint = '/agent-connections/shift'
const connectionCode = 'ABCDE-FGHIJ'
const codeExpiresAt = '2026-12-01T03:35:00Z'
const expectedAccessExpiresAt = '2026-12-01T11:31:00Z'
const expiresAt = '2026-12-01T11:30:00Z'
const resources = [
  {
    path: '/agent/products',
    title: 'Products',
    description: 'Allow this client to read your product catalog.',
  },
  { path: '/agent/requests', title: 'Requests' },
  { path: '/agent/unpublish', title: 'Unpublish', confirmed: true },
]
const http = vi.mocked(adminFetch)
let remove: (() => void) | undefined
afterEach(() => {
  remove?.()
  remove = undefined
  http.mockReset()
})

function setup(locale: 'en' | 'ru' = 'en') {
  applyLocale(locale)
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(ShiftConsent)
  app.mount(root)
  remove = () => {
    app.unmount()
    root.remove()
  }
  return {
    root,
    button(label: string) {
      return Array.from(root.querySelectorAll('button')).find(
        (button) => button.textContent?.trim() === label,
      )
    },
    check(label: string) {
      const fieldLabel = Array.from(root.querySelectorAll('label')).find(
        (item) => item.textContent?.trim() === label,
      )
      if (!fieldLabel) throw new Error(`Missing checkbox: ${label}`)
      return document.getElementById(fieldLabel.htmlFor)!
    },
    async submitCode(code: string) {
      const input = root.querySelector('input[name="code"]') as HTMLInputElement
      input.value = code
      input.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
      root.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    },
  }
}

function describedBy(checkbox: HTMLElement) {
  return checkbox
    .getAttribute('aria-describedby')
    ?.split(' ')
    .map((id) => document.getElementById(id)?.textContent)
    .join(' ')
}

function verification(available = resources, remember = true, consentID = 'browser-consent') {
  return Response.json({
    consent_id: consentID,
    remember_client: remember,
    expires_at: codeExpiresAt,
    expected_access_expires_at: expectedAccessExpiresAt,
    resources: available,
  })
}

it('checks one code then submits only the explicitly selected read and action access', async () => {
  const page = setup()
  http.mockResolvedValueOnce(verification(resources, false))
  await page.submitCode(' abcde-fghij ')
  await vi.waitFor(() => expect(page.button('Allow selected access')?.disabled).toBe(true))
  expect(http).toHaveBeenCalledTimes(1)
  expect(http).toHaveBeenCalledWith(
    endpoint + '/verify',
    expect.objectContaining({ body: JSON.stringify({ code: connectionCode }) }),
  )
  expect(page.root.querySelector('input[name="code"]')).toBeNull()
  expect(document.activeElement?.textContent).toContain('Choose which access to allow')
  expect(
    Array.from(page.root.querySelectorAll('legend')).map((label) => label.textContent),
  ).toEqual(['Read', 'Actions with confirmation'])
  expect(describedBy(page.check('Unpublish'))).toContain(
    'Each proposal requires your confirmation in this browser.',
  )
  expect(page.root.textContent).toContain('The client has not confirmed that it saved access.')
  const summary = page.root.querySelector('aside')!
  expect(summary.textContent).toContain('Code expires at')
  expect(summary.textContent).toContain('No resources selected.')
  expect(summary.querySelector('time')?.dateTime).toBe(codeExpiresAt)
  for (const resource of resources) {
    expect(page.check(resource.title).getAttribute('aria-checked')).toBe('false')
  }
  page.check('Products').click()
  page.check('Unpublish').click()
  await nextTick()
  expect(describedBy(page.check('Products'))).toContain(resources[0].description)
  expect(summary.textContent).toContain('Estimated access expiry')
  expect(summary.querySelector('[role="status"]')?.textContent).toContain('Permissions selected: 2')
  expect(Array.from(summary.querySelectorAll('time'), (time) => time.dateTime)).toEqual([
    expectedAccessExpiresAt,
    codeExpiresAt,
  ])
  expect(Array.from(summary.querySelectorAll('li'), (item) => item.textContent?.trim())).toEqual([
    'Products',
    'Unpublish',
  ])
  http.mockResolvedValueOnce(
    Response.json({
      status: 'approved',
      paths: ['/agent/products', '/agent/unpublish'],
      expires_at: expiresAt,
    }),
  )
  page.button('Allow selected access')!.click()
  await vi.waitFor(() =>
    expect(page.root.querySelector('[role="status"]')?.textContent).toContain(
      'Shift access granted.',
    ),
  )
  expect(page.root.querySelector('time')?.dateTime).toBe(expiresAt)
  expect(page.root.textContent).toContain('Access granted: 2')
  expect(http).toHaveBeenLastCalledWith(
    endpoint + '/approve',
    expect.objectContaining({
      body: JSON.stringify({
        consent_id: 'browser-consent',
        paths: ['/agent/products', '/agent/unpublish'],
      }),
    }),
  )
})

it('shows the delegated write in the summary and submits its explicit operation ID', async () => {
  const page = setup()
  const path = '/agent/edit-draft'
  const operationId = 'products.editDraft'
  const draft = {
    path,
    title: 'Edit draft',
    group: 'Products',
    scope: 'Own drafts',
    version: 'v1',
    operationId,
    policy: 'delegated',
  }
  http.mockResolvedValueOnce(verification([draft]))
  await page.submitCode(connectionCode)
  await vi.waitFor(() => expect(page.button('Allow selected access')?.disabled).toBe(true))
  expect(page.check('Edit draft').getAttribute('aria-checked')).toBe('false')
  expect(describedBy(page.check('Edit draft'))).toContain('Own drafts')
  page.check('Edit draft').click()
  await nextTick()
  expect(page.root.querySelector('aside')?.textContent).toContain(
    'Changes without per-action confirmation',
  )
  http.mockResolvedValueOnce(
    Response.json({ status: 'approved', paths: [path], expires_at: expiresAt }),
  )
  page.button('Allow selected access')!.click()
  await vi.waitFor(() =>
    expect(http).toHaveBeenLastCalledWith(
      endpoint + '/approve',
      expect.objectContaining({
        body: JSON.stringify({
          consent_id: 'browser-consent',
          paths: [path],
          delegated: [operationId],
        }),
      }),
    ),
  )
})

it('shows Russian draft permission details and updates the count for group selection', async () => {
  const page = setup('ru')
  const drafts = [
    {
      path: '/agent/draft-products',
      title: 'Read draft product text',
      description: 'Read the name, description and revision of your own draft products.',
      group: 'Products',
    },
    {
      path: '/agent/products-edit-draft',
      title: 'Edit draft product text',
      group: 'Products',
      scope: 'Own draft products. Name and description only.',
      operationId: 'starter.products-edit-draft',
      version: '1',
      policy: 'delegated',
      tools: [{ name: 'edit_draft', description: 'Edit your draft', fields: ['title'] }],
    },
  ]
  http.mockResolvedValueOnce(verification(drafts))
  await page.submitCode(connectionCode)
  await vi.waitFor(() => expect(page.root.querySelector('legend')?.textContent).toBe('Товары'))
  expect(page.root.textContent).toContain('номер версии своих черновиков товаров')
  const trigger = page.root.querySelector<HTMLButtonElement>(
    'button[aria-label="Подробнее: Редактировать текст черновика товара"]',
  )!
  trigger.focus()
  trigger.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).not.toBeNull())
  const dialog = document.querySelector('[role="dialog"]')!
  expect(dialog.querySelector('h2')?.textContent).toContain('Редактировать текст черновика товара')
  expect(dialog.textContent).toContain('Изменения без подтверждения каждого действия')
  expect(dialog.textContent).toContain('Свои черновики товаров. Только название и описание.')
  expect(dialog.textContent).toContain('edit_draft')
  expect(dialog.textContent).toContain('Edit your draft')
  expect(dialog.textContent).toContain('title')
  dialog.querySelector<HTMLButtonElement>('button[data-part="close"]')!.click()
  await vi.waitFor(() => {
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  const group = page.check('Выбрать все операции в группе')
  const status = page.root.querySelector('aside [role="status"]')!
  group.click()
  await nextTick()
  expect(status.textContent).toContain('Выбрано разрешений: 2')
  group.click()
  await nextTick()
  expect(status.textContent).toContain('Ресурсы ещё не выбраны.')
})

it('starts a new consent with every resource unchecked after the previous consent becomes unavailable', async () => {
  const page = setup()
  http.mockResolvedValueOnce(verification())
  await page.submitCode(connectionCode)
  await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
  page.check('Products').click()
  await nextTick()
  http
    .mockResolvedValueOnce(new Response(null, { status: 409 }))
    .mockResolvedValueOnce(Response.json({ status: 'pending' }))
    .mockResolvedValueOnce(new Response(null, { status: 409 }))
  page.button('Allow selected access')!.click()
  await vi.waitFor(() => expect(page.button('Enter a new code')).toBeDefined())
  page.button('Enter a new code')!.click()
  await nextTick()
  http.mockResolvedValueOnce(verification(resources, true, 'new-consent'))
  await page.submitCode('JKLMN-PQRST')
  await vi.waitFor(() => expect(page.button('Allow selected access')?.disabled).toBe(true))
  expect(page.check('Products').getAttribute('aria-checked')).toBe('false')
})

it('returns focus to the input for malformed codes and reports expired codes safely', async () => {
  const page = setup()
  await page.submitCode('invalid')
  const input = page.root.querySelector('input[name="code"]')!
  await vi.waitFor(() => expect(document.activeElement).toBe(input))
  expect(http).not.toHaveBeenCalled()
  expect(input.getAttribute('aria-invalid')).toBe('true')
  expect(document.getElementById(input.getAttribute('aria-describedby')!)?.textContent).toContain(
    'Use the format ABCDE-FGHIJ.',
  )

  http.mockResolvedValueOnce(Response.json({ error: 'internal information' }, { status: 410 }))
  await page.submitCode(connectionCode)
  await vi.waitFor(() =>
    expect(page.root.textContent).toContain('The code is invalid, expired or already used.'),
  )
  expect(page.root.textContent).not.toContain('internal information')
  expect(document.activeElement).toBe(input)
})

it.each([
  { paths: ['/agent/products'], message: 'Return to the MCP client and follow its next step.' },
  { paths: [], message: 'All access granted by this request has already been revoked.' },
])(
  'recovers a lost decision response through GET and shows $message',
  async ({ paths, message }) => {
    const page = setup()
    http.mockResolvedValueOnce(verification())
    await page.submitCode(connectionCode)
    await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
    page.check('Products').click()
    await nextTick()
    http
      .mockRejectedValueOnce(new TypeError('Connection reset after POST'))
      .mockResolvedValueOnce(new Response(null, { status: 503 }))
      .mockResolvedValueOnce(Response.json({ status: 'approved', paths, expires_at: expiresAt }))
    page.button('Allow selected access')!.click()
    await vi.waitFor(() => expect(page.button('Check result')).toBeDefined())
    expect(page.button('Allow selected access')).toBeUndefined()
    page.button('Check result')!.click()
    await vi.waitFor(() => expect(page.root.textContent).toContain(message))
    expect(page.root.textContent).toContain('Shift access granted.')
    expect(http.mock.calls.map(([path, init]) => [path, init?.method])).toEqual([
      [endpoint + '/verify', 'POST'],
      [endpoint + '/approve', 'POST'],
      [endpoint + '/status/browser-consent', 'GET'],
      [endpoint + '/status/browser-consent', 'GET'],
    ])
  },
)

it.each(['conflict', 'lost response'])(
  'checks scope after a %s and supports explicit denial',
  async (mode) => {
    const page = setup()
    http.mockResolvedValueOnce(verification())
    await page.submitCode(connectionCode)
    await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
    page.check('Products').click()
    page.check('Requests').click()
    await nextTick()
    if (mode === 'conflict') http.mockResolvedValueOnce(new Response(null, { status: 409 }))
    else http.mockRejectedValueOnce(new TypeError('Connection reset after POST'))
    http
      .mockResolvedValueOnce(Response.json({ status: 'pending' }))
      .mockResolvedValueOnce(verification([resources[0], resources[2]]))
    page.button('Allow selected access')!.click()
    await vi.waitFor(() => expect(page.root.textContent).toContain('Available access changed.'))
    expect(page.root.textContent).not.toContain('Requests')
    expect(page.check('Products').getAttribute('aria-checked')).toBe('true')
    expect(page.check('Unpublish').getAttribute('aria-checked')).toBe('false')
    expect(http.mock.calls.slice(1).map(([path]) => path)).toEqual([
      endpoint + '/approve',
      endpoint + '/status/browser-consent',
      endpoint + '/verify',
    ])

    http.mockResolvedValueOnce(Response.json({ status: 'denied' }))
    page.button('Deny request')!.click()
    await vi.waitFor(() => expect(page.root.textContent).toContain('Shift access denied.'))
    expect(page.root.textContent).toContain('restart the MCP client after it receives the denial')
    expect(http).toHaveBeenLastCalledWith(
      endpoint + '/deny',
      expect.objectContaining({ body: JSON.stringify({ consent_id: 'browser-consent' }) }),
    )
  },
)

it('lets the operator deny the same pending consent after losing all permissions', async () => {
  const page = setup()
  http.mockResolvedValueOnce(verification())
  await page.submitCode(connectionCode)
  await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
  page.check('Products').click()
  await nextTick()

  http
    .mockResolvedValueOnce(new Response(null, { status: 409 }))
    .mockResolvedValueOnce(Response.json({ status: 'pending' }))
    .mockResolvedValueOnce(verification([]))
  page.button('Allow selected access')!.click()
  await vi.waitFor(() =>
    expect(page.root.querySelector('[role="alert"]')?.textContent).toContain(
      'There is no available access for this request.',
    ),
  )
  expect(page.button('Allow selected access')?.disabled).toBe(true)
  expect(page.button('Deny request')?.disabled).toBe(false)
  expect(page.root.querySelector('[role="checkbox"]')).toBeNull()
  expect(http).toHaveBeenLastCalledWith(
    endpoint + '/verify',
    expect.objectContaining({
      body: JSON.stringify({ code: connectionCode, consent_id: 'browser-consent' }),
    }),
  )

  http.mockResolvedValueOnce(Response.json({ status: 'denied' }))
  page.button('Deny request')!.click()
  await vi.waitFor(() => expect(page.root.textContent).toContain('Shift access denied.'))
  expect(http).toHaveBeenLastCalledWith(
    endpoint + '/deny',
    expect.objectContaining({ body: JSON.stringify({ consent_id: 'browser-consent' }) }),
  )
})

it('keeps the original consent lookup if the current code returns a different consent', async () => {
  const page = setup()
  http.mockResolvedValueOnce(verification())
  await page.submitCode(connectionCode)
  await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
  page.check('Products').click()
  await nextTick()
  http
    .mockRejectedValueOnce(new TypeError('Connection reset after POST'))
    .mockResolvedValueOnce(Response.json({ status: 'pending' }))
    .mockResolvedValueOnce(verification(resources, true, 'different-consent'))
    .mockResolvedValueOnce(
      Response.json({ status: 'approved', paths: ['/agent/products'], expires_at: expiresAt }),
    )
  page.button('Allow selected access')!.click()
  await vi.waitFor(() => expect(page.button('Check result')).toBeDefined())
  page.button('Check result')!.click()
  await vi.waitFor(() => expect(page.root.textContent).toContain('Shift access granted.'))
  expect(http).toHaveBeenLastCalledWith(
    endpoint + '/status/browser-consent',
    expect.objectContaining({ method: 'GET' }),
  )
})

it.each([404, 429, 503])(
  'can recover a late commit when a scope refresh reports %s',
  async (status) => {
    const page = setup()
    http.mockResolvedValueOnce(verification())
    await page.submitCode(connectionCode)
    await vi.waitFor(() => expect(page.button('Allow selected access')).toBeDefined())
    page.check('Products').click()
    await nextTick()
    http
      .mockRejectedValueOnce(new TypeError('Connection reset after POST'))
      .mockResolvedValueOnce(Response.json({ status: 'pending' }))
      .mockResolvedValueOnce(new Response(null, { status }))
      .mockResolvedValueOnce(
        Response.json({ status: 'approved', paths: ['/agent/products'], expires_at: expiresAt }),
      )
    page.button('Allow selected access')!.click()
    await vi.waitFor(() => expect(page.button('Check result')).toBeDefined())
    page.button('Check result')!.click()
    await vi.waitFor(() => expect(page.root.textContent).toContain('Shift access granted.'))
    expect(http.mock.calls.filter(([path]) => path === endpoint + '/approve')).toHaveLength(1)
  },
)
