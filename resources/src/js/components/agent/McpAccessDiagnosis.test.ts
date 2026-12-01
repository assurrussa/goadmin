import { createApp, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { applyLocale } from '@/i18n'
import { adminFetch } from '@/http'
import McpAccessDiagnosis from './McpAccessDiagnosis.vue'

vi.mock('@/http', () => ({
  adminFetch: vi.fn(),
  sessionCoordinator: {
    subscribe: vi.fn(() => () => {}),
    commandFence: vi.fn(() => ({ epoch: 'test', generation: 1 })),
    assertCommandFence: vi.fn(),
  },
}))
const http = vi.mocked(adminFetch)
const operation = {
  id: 'starter.withdraw',
  title: 'Review withdrawal',
  policy: 'confirmed',
  proof: 'selection-proof',
  transports: ['remote', 'shift'],
}
const expiresAt = '2026-12-01T12:00:00Z'
const fixtureConnections = [
  {
    ref: 'one',
    id: 'first-client',
    path: '/mcp',
    transport: 'remote',
    title: 'First client',
    expiresAt,
  },
  {
    ref: 'two',
    id: 'second-client',
    path: '/mcp',
    transport: 'remote',
    title: 'Second client',
    expiresAt,
  },
]
let cleanup: (() => void) | undefined

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  vi.clearAllMocks()
  http.mockReset()
})

function setup(connections: typeof fixtureConnections = []) {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(McpAccessDiagnosis, {
    options: { operations: [operation], transports: ['remote', 'shift'] },
    connections,
  })
  app.mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  return root
}

function setValue(input: HTMLInputElement | HTMLSelectElement, value: string) {
  input.value = value
  input.dispatchEvent(
    new Event(input instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }),
  )
}

it('finds visible operations with zero connections and gives a client-specific next step', async () => {
  const root = setup()
  setValue(root.querySelector('input')!, 'withdraw')
  await nextTick()
  setValue(root.querySelectorAll('select')[2], operation.id)
  await nextTick()
  http.mockResolvedValueOnce(
    Response.json({
      connection: 'not_found',
      availability: 'not_checked',
      policy: 'confirmed',
      next: 'connect_remote',
      checkedAt: expiresAt,
    }),
  )
  root.querySelector('button')!.click()
  await vi.waitFor(() => {
    const status = root.querySelector('[role="status"]')
    expect(status?.textContent).toContain('No active connection found.')
    expect(status?.textContent).toContain('Operator-confirmed action')
    expect(status?.textContent).toContain('Request consent again from your Remote MCP client')
    expect(status?.querySelector('a')?.textContent).toContain('Refresh connections')
    expect(status?.querySelector('time')?.dateTime).toBe(expiresAt)
  })
  expect(http).toHaveBeenCalledWith(
    '/agent-connections/access/diagnose',
    expect.objectContaining({
      body: JSON.stringify({
        transport: 'remote',
        path: '',
        connectionId: '',
        operationId: operation.id,
        proof: operation.proof,
      }),
      cache: 'no-store',
    }),
  )
})

it('checks the selected connection, retries a failed check and discards replies for a previous selection', async () => {
  const root = setup(fixtureConnections)
  const [, connection, operationSelect] = root.querySelectorAll('select')
  setValue(connection, 'two')
  setValue(operationSelect, operation.id)
  await nextTick()
  http.mockRejectedValueOnce(new Error('disconnected'))
  root.querySelector('button')!.click()
  await vi.waitFor(() => {
    expect(root.querySelector('[role="status"]')?.textContent).toContain('could not check access')
    expect(root.querySelector('button')?.textContent).toContain('Check again')
  })
  expect(JSON.parse(http.mock.calls[0][1]!.body as string).connectionId).toBe('second-client')

  let resolve!: (response: Response) => void
  http.mockReturnValueOnce(
    new Promise((finish) => {
      resolve = finish
    }),
  )
  root.querySelector('button')!.click()
  setValue(operationSelect, '')
  resolve(
    Response.json({
      connection: 'active',
      availability: 'available',
      policy: 'confirmed',
      checkedAt: expiresAt,
    }),
  )
  await nextTick()
  expect(http.mock.calls[1][1]?.signal?.aborted).toBe(true)
  expect(operationSelect.value).toBe('')
  expect(root.querySelector('[role="status"]')).toBeNull()
})

it('offers refreshed inventory when a connection appeared after the page loaded', async () => {
  const root = setup()
  setValue(root.querySelectorAll('select')[2], operation.id)
  await nextTick()
  http.mockResolvedValueOnce(
    Response.json({
      connection: 'active',
      availability: 'choose_connection',
      next: 'refresh_connections',
      checkedAt: expiresAt,
    }),
  )
  root.querySelector('button')!.click()
  await vi.waitFor(() => {
    const status = root.querySelector('[role="status"]')
    expect(status?.textContent).toContain('Active connections are available')
    expect(status?.querySelector('a')?.getAttribute('href')).toBe('/agent-connections/access')
    expect(status?.textContent).not.toContain('Request consent again')
  })
})

it.each([
  ['permission_denied', 'check_role', 'unavailable to your current role'],
  [
    'selection_unavailable',
    'refresh_operations',
    'Refresh the operation list to check this selection.',
  ],
])(
  'removes a stale operation and offers an operation-list reload for %s',
  async (availability, next, explanation) => {
    const root = setup()
    const operationSelect = root.querySelectorAll('select')[2]
    setValue(operationSelect, operation.id)
    await nextTick()
    http.mockResolvedValueOnce(
      Response.json({
        connection: 'not_checked',
        availability,
        next,
        checkedAt: expiresAt,
      }),
    )
    root.querySelector('button')!.click()
    await vi.waitFor(() => {
      expect(root.querySelector('[role="status"]')?.textContent).toContain(explanation)
      const refresh = root.querySelector('[role="status"] a')
      expect(refresh?.textContent).toContain('Refresh operations')
      expect(refresh?.getAttribute('href')).toBe('/agent-connections/access')
      expect(root.textContent).not.toContain('Review withdrawal')
      expect(root.querySelector('button')?.disabled).toBe(true)
    })
  },
)
