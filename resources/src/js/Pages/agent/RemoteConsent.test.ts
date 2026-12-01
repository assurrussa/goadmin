import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import { applyLocale } from '@/i18n'
import RemoteConsent from './RemoteConsent.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

const submitURL = '/mcp/oauth/authorize?state=test-state'
const intent = 'remote-consent-fixture'
const refreshLabel = 'Allow the client to refresh access'
const operations = [
  {
    id: 'starter.products-read-draft',
    title: 'Read draft product text',
    description: 'Read the name, description and revision of your own draft products.',
    group: 'Products',
    scope: 'Own draft products. Name, description and revision.',
    policy: 'read',
    version: '1',
  },
  {
    id: 'read.agent.products',
    title: 'Read catalog',
    description: 'Read product listings.',
    group: 'products',
    scope: '',
    policy: 'read',
    version: '1',
  },
  {
    id: 'read.agent.product-events',
    title: 'Read product journal',
    description: 'Read product history.',
    group: 'product-events',
    scope: '',
    policy: 'read',
    version: '1',
  },
  {
    id: 'starter.product-unpublish',
    title: 'Review withdrawal',
    description: 'Propose withdrawing a product.',
    group: 'starter',
    scope: 'Own products.',
    policy: 'confirmed',
    version: '1',
    tools: [
      {
        name: 'propose_withdrawal',
        description: 'Create a proposal for the operator.',
        fields: ['proposal_id'],
      },
    ],
  },
  {
    id: 'starter.products-edit-draft',
    title: 'Edit draft product text',
    description: 'Edit the name or description of a draft product you own.',
    group: 'Products',
    scope: 'Own draft products. Name and description only.',
    policy: 'delegated',
    version: '1',
  },
  {
    id: 'read.agent.requests',
    title: 'Read requests',
    description: 'Read requests for the current account.',
    group: 'requests',
    scope: '',
    policy: 'read',
    version: '1',
  },
] as const

const http = vi.mocked(adminFetch)
let cleanup: (() => void) | undefined

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  http.mockReset()
  applyLocale('en')
})

function setup(locale: 'en' | 'ru' = 'en', offlineAvailable = true) {
  applyLocale(locale)
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(RemoteConsent, {
    intent,
    submitURL,
    clientID: 'remote-client-fixture',
    operations,
    offlineAvailable,
  })
  app.mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }

  return {
    root,
    checkbox(name: string) {
      return Array.from(root.querySelectorAll<HTMLElement>('[role="checkbox"]')).find(
        (checkbox) =>
          (
            checkbox.getAttribute('aria-label') ||
            referencedText(checkbox.getAttribute('aria-labelledby')) ||
            root.querySelector<HTMLLabelElement>(`label[for="${checkbox.id}"]`)?.textContent
          )?.trim() === name,
      )
    },
    button(name: string) {
      return Array.from(root.querySelectorAll('button')).find(
        (button) => button.textContent?.trim() === name,
      )
    },
  }
}

function referencedText(ids: string | null) {
  return (ids ?? '')
    .split(/\s+/)
    .map((id) => document.getElementById(id)?.textContent?.trim() ?? '')
    .join(' ')
}

it('groups operations and keeps policy details accessible without selecting access', async () => {
  const page = setup('ru')
  const groups = Array.from(page.root.querySelectorAll('fieldset'))
  expect(groups.map((group) => group.querySelector('legend')?.textContent?.trim())).toEqual([
    'Товары',
    'Заявки',
  ])
  expect(groups[0].querySelectorAll('[role="checkbox"]')).toHaveLength(6)
  expect(groups[1].querySelectorAll('[role="checkbox"]')).toHaveLength(1)

  const read = page.checkbox('Читать текст черновика товара')!
  const confirmed = page.checkbox('Review withdrawal')!
  const delegated = page.checkbox('Редактировать текст черновика товара')!
  expect(groups[0].contains(read)).toBe(true)
  expect(groups[0].contains(confirmed)).toBe(true)
  expect(groups[0].contains(delegated)).toBe(true)
  expect(groups[1].contains(page.checkbox('Read requests')!)).toBe(true)
  expect(referencedText(read.getAttribute('aria-describedby'))).toContain(
    'номер версии своих черновиков товаров',
  )
  expect(referencedText(delegated.getAttribute('aria-describedby'))).toContain(
    'Свои черновики товаров. Только название и описание.',
  )
  expect(referencedText(confirmed.getAttribute('aria-describedby'))).toContain(
    'Propose withdrawing a product.',
  )
  expect(referencedText(read.getAttribute('aria-describedby'))).toContain('Доступ для чтения')
  expect(referencedText(confirmed.getAttribute('aria-describedby'))).toContain(
    'Действие с подтверждением оператора',
  )
  expect(referencedText(delegated.getAttribute('aria-describedby'))).toContain(
    'Изменения без подтверждения каждого действия',
  )

  const trigger = page.root.querySelector<HTMLButtonElement>(
    'button[aria-label="Подробнее: Review withdrawal"]',
  )!
  trigger.focus()
  trigger.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).not.toBeNull())
  const dialog = document.querySelector('[role="dialog"]')!
  expect(dialog.querySelector('h2')?.textContent).toContain('Review withdrawal')
  expect(dialog.textContent).toContain('Propose withdrawing a product.')
  expect(dialog.textContent).toContain('Действие с подтверждением оператора')
  expect(dialog.textContent).toContain('Own products.')
  expect(dialog.textContent).toContain('propose_withdrawal')
  expect(dialog.textContent).toContain('proposal_id')
  expect(dialog.textContent).toContain(
    'Каждое предложение должен отдельно подтвердить в админке администратор, выдавший доступ.',
  )
  dialog.querySelector<HTMLButtonElement>('button[data-part="close"]')!.click()
  await vi.waitFor(() => {
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  const checkboxes = Array.from(page.root.querySelectorAll('[role="checkbox"]'))
  expect(checkboxes).toHaveLength(operations.length + 2)
  expect(checkboxes.every((element) => element.getAttribute('aria-checked') === 'false')).toBe(true)
  expect(page.button('Разрешить доступ')?.disabled).toBe(true)
  expect(http).not.toHaveBeenCalled()
})

it('selects only the requested group and submits the final choice after approval', async () => {
  const page = setup()
  const group = page.checkbox('Select all in this group')!
  const draft = page.checkbox('Read draft product text')!
  const requests = page.checkbox('Read requests')!
  const summary = page.root.querySelector('aside')!
  const approval = page.button('Allow access')!

  expect(approval.disabled).toBe(true)
  draft.click()
  requests.click()
  await nextTick()
  expect(group.getAttribute('aria-checked')).toBe('false')

  group.click()
  await nextTick()
  expect(group.getAttribute('aria-checked')).toBe('true')
  expect(summary.textContent).toContain('Permissions selected: 6')

  group.click()
  await nextTick()
  expect(group.getAttribute('aria-checked')).toBe('false')
  expect(draft.getAttribute('aria-checked')).toBe('false')
  expect(requests.getAttribute('aria-checked')).toBe('true')
  expect(summary.textContent).toContain('Permissions selected: 1')

  requests.click()
  group.click()
  await nextTick()
  expect(Array.from(summary.querySelectorAll('li'), (item) => item.textContent?.trim())).toEqual([
    'Read draft product text',
    'Read catalog',
    'Read product journal',
    'Review withdrawal',
    'Edit draft product text',
  ])
  expect(http).not.toHaveBeenCalled()

  http.mockResolvedValueOnce(new Response(null, { status: 503 }))
  approval.click()
  await vi.waitFor(() => {
    expect(http).toHaveBeenCalledExactlyOnceWith(
      submitURL,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          intent,
          operations: [
            'starter.products-read-draft',
            'read.agent.products',
            'read.agent.product-events',
            'starter.product-unpublish',
            'starter.products-edit-draft',
          ],
          offline: false,
          decline: false,
        }),
      }),
    )
  })
})

it('loads templates against the Remote operation catalog', async () => {
  const page = setup()
  http.mockResolvedValueOnce(Response.json({ version: 1, templates: [] }))
  const templates = page.root.querySelector('details')!
  templates.open = true
  templates.dispatchEvent(new Event('toggle'))

  await vi.waitFor(() =>
    expect(http).toHaveBeenCalledExactlyOnceWith(
      '/agent-connections/templates?transport=remote',
      expect.objectContaining({ method: 'GET' }),
    ),
  )
})

it.each([
  { offlineAvailable: true, chooseRefresh: true },
  { offlineAvailable: true, chooseRefresh: false },
  { offlineAvailable: false, chooseRefresh: false },
])(
  'submits exactly the selected IDs with refresh available=$offlineAvailable selected=$chooseRefresh',
  async ({ offlineAvailable, chooseRefresh }) => {
    const page = setup('en', offlineAvailable)
    http.mockResolvedValueOnce(new Response(null, { status: 503 }))
    page.checkbox('Read draft product text')!.click()
    page.checkbox('Review withdrawal')!.click()
    await nextTick()
    page.checkbox('Read draft product text')!.click()
    page.checkbox('Edit draft product text')!.click()
    if (chooseRefresh) page.checkbox(refreshLabel)!.click()
    if (!offlineAvailable) expect(page.checkbox(refreshLabel)).toBeUndefined()
    await nextTick()
    expect(page.button('Allow access')?.disabled).toBe(false)
    page.button('Allow access')!.click()

    await vi.waitFor(() =>
      expect(page.root.querySelector('[role="alert"]')?.textContent).toContain('try again'),
    )
    expect(page.button('Allow access')?.disabled).toBe(false)
    expect(page.checkbox('Review withdrawal')?.getAttribute('aria-checked')).toBe('true')
    expect(http).toHaveBeenCalledExactlyOnceWith(
      submitURL,
      expect.objectContaining({
        method: 'POST',
        mode: 'same-origin',
        referrerPolicy: 'strict-origin',
        body: JSON.stringify({
          intent,
          operations: ['starter.product-unpublish', 'starter.products-edit-draft'],
          offline: chooseRefresh,
          decline: false,
        }),
      }),
    )
  },
)

it('directs the operator to restart from the MCP client when the request is stale', async () => {
  const page = setup()
  http.mockResolvedValueOnce(new Response(null, { status: 403 }))
  page.checkbox('Read catalog')!.click()
  await nextTick()
  page.button('Allow access')!.click()

  await vi.waitFor(() => {
    const alert = page.root.querySelector('[role="alert"]')?.textContent
    expect(alert).toMatch(/(start|restart|new).*(MCP client)/i)
    expect(alert).not.toContain('Check your access and try again')
    expect(page.button('Allow access')?.disabled).toBe(true)
    expect(page.button('Deny access')?.disabled).toBe(true)
    expect(page.checkbox('Select all in this group')?.hasAttribute('disabled')).toBe(true)
  })
  expect(http).toHaveBeenCalledTimes(1)
})
