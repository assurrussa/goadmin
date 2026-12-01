import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import { applyLocale } from '@/i18n'
import IssuedAccess from './IssuedAccess.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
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
})

function setup(items = resources) {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(IssuedAccess, { resources: items })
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
