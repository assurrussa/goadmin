import { createApp, nextTick, reactive } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import type { SessionState } from '@/http/session'
import { applyLocale } from '@/i18n'
import IssuedAccess from './IssuedAccess.vue'

const page = reactive({ props: { adminSessionMaintenance: { sessionEpoch: 'first' } } })
let sessionState: SessionState = 'ready'
vi.mock('@inertiajs/vue3', async (original) => ({
  ...(await original<typeof import('@inertiajs/vue3')>()),
  usePage: () => page,
}))
vi.mock('@/http', () => ({
  adminFetch: vi.fn(),
  sessionCoordinator: {
    getState: () => sessionState,
    subscribe: () => () => {},
    commandFence: () => ({ epoch: 'first', generation: 1 }),
    assertCommandFence: () => {},
  },
}))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

const http = vi.mocked(adminFetch)
const expiresAt = '2026-12-01T12:00:00Z'
const shift = { id: 'shared-shift', kind: 'read', shift: true, expiresAt }
const products = {
  path: '/agent/products',
  title: 'Products',
  available: true,
  connections: [shift],
}
const resources = [
  {
    path: '/mcp',
    title: 'Remote MCP',
    available: false,
    remote: true,
    connections: [
      {
        id: 'remote-grant',
        kind: 'oauth',
        clientId: 'fixture-oauth-client',
        expiresAt,
        operations: [
          {
            id: 'starter.product-unpublish',
            title: 'Review withdrawal',
            policy: 'confirmed',
          },
        ],
        unavailable: 2,
      },
    ],
  },
  products,
  { path: '/agent/requests', title: 'Requests', available: true, connections: [shift] },
  {
    path: '/agent/retired',
    available: false,
    connections: [{ id: 'individual-grant', kind: 'read', expiresAt }],
  },
]
let cleanup: (() => void) | undefined

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  http.mockReset()
  sessionState = 'ready'
  page.props.adminSessionMaintenance.sessionEpoch = 'first'
})

it('does not render cached inventory when the session is already terminal at mount', () => {
  sessionState = 'access_denied'
  const root = setup()
  expect(root.textContent).toContain('Refresh connections')
  expect(root.textContent).not.toContain('fixture-oauth-client')
  expect(root.textContent).not.toContain('Check operation access')
})

function setup(items = resources, unavailable = false) {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(IssuedAccess, {
    resources: items,
    diagnosis: { operations: [], transports: [], unavailable },
  })
  app.mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  return root
}

it('shows live permissions and revokes only the selected resource within a shift', async () => {
  const root = setup()
  expect(root.querySelector('a')?.getAttribute('href')).toBe('/agent-connections')
  const sections = Array.from(root.querySelectorAll('section'))
  expect(sections.map((section) => section.querySelector('h2')?.textContent?.trim())).toEqual([
    'Remote connections',
    'Shift access',
    'Individual access',
  ])
  expect(sections[0].textContent).toContain('fixture-oauth-client')
  expect(sections[0].textContent).toContain('Review withdrawal')
  expect(sections[0].textContent).toContain('Operator-confirmed action')
  expect(sections[0].textContent).toContain('Permissions no longer available: 2')
  expect(sections[2].textContent).toContain('Access unavailable')
  expect(root.querySelector('time')?.dateTime).toBe(expiresAt)

  const [first, next] = sections[1].querySelectorAll<HTMLButtonElement>('button')
  first.focus()
  let resolve!: (response: Response) => void
  http.mockReturnValueOnce(new Promise((finish) => (resolve = finish)))
  first.click()
  await nextTick()
  expect(first.disabled).toBe(true)
  expect(next.disabled).toBe(false)
  resolve(new Response(null, { status: 503 }))

  await vi.waitFor(() => {
    expect(root.querySelector('[role="alert"]')?.textContent).toContain('Reload this page')
    expect(first.isConnected).toBe(true)
    expect(document.activeElement).toBe(first)
  })

  http.mockResolvedValueOnce(new Response(null, { status: 204 }))
  first.click()
  await vi.waitFor(() => {
    expect(root.querySelector('[role="status"]')?.textContent).toContain('Access closed.')
    expect(sections[1].querySelectorAll('li[data-issued-connection]')).toHaveLength(1)
    expect(document.activeElement).toBe(next)
  })
  expect(sections[1].textContent).toContain('Requests')
  expect(http).toHaveBeenCalledTimes(2)
  for (const call of http.mock.calls) {
    expect(call).toEqual([
      '/agent-connections/revoke',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ path: '/agent/products', connectionId: 'shared-shift' }),
      }),
    ])
  }
})

it('returns focus to the page title after the last access is revoked', async () => {
  const root = setup([products])
  const button = root.querySelector('button')!
  http.mockResolvedValueOnce(new Response(null, { status: 204 }))
  button.focus()
  button.click()
  await vi.waitFor(() => {
    expect(root.textContent).toContain('No active MCP connections.')
    expect(document.activeElement).toBe(root.querySelector('h1'))
  })
})

it('drops the previous inventory on login change until the page is refreshed', async () => {
  const root = setup()
  expect(root.textContent).toContain('fixture-oauth-client')
  page.props.adminSessionMaintenance.sessionEpoch = 'second'
  await nextTick()
  expect(root.textContent).not.toContain('fixture-oauth-client')
  expect(root.textContent).not.toContain('Review withdrawal')
  expect(root.querySelector('form')).toBeNull()
  expect(root.textContent).toContain('Refresh connections')
})

it('does not claim an empty inventory when loading connections failed', () => {
  const root = setup([], true)
  expect(root.textContent).not.toContain('No active MCP connections.')
  expect(root.textContent).toContain('could not check access')
})
