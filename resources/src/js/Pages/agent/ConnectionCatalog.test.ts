import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import { applyLocale } from '@/i18n'
import Connections from './ConnectionCatalog.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

it('exports only selected paths and retains a connection when revocation fails', async () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    resources: [
      { path: '/agent/products', title: 'Products', available: true, connections: [] },
      {
        path: '/agent/retired',
        available: false,
        connections: [{ id: 'old-connection', kind: 'read', expiresAt: '2026-11-29T14:22:00Z' }],
      },
    ],
  })
  app.mount(root)
  try {
    expect(root.querySelector('a[href="/agent-connections/shift"]')).toBeNull()
    const submit = root.querySelector('header button') as HTMLButtonElement
    expect(submit.disabled).toBe(true)
    expect(root.querySelector('time')?.dateTime).toBe('2026-11-29T14:22:00Z')
    expect(root.querySelectorAll('[role="checkbox"]')).toHaveLength(1)
    ;(root.querySelector('[role="checkbox"]') as HTMLElement).click()
    await nextTick()
    expect(submit.disabled).toBe(false)
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 403 }))
    submit.click()
    await vi.waitFor(() =>
      expect(root.querySelector('[role="alert"]')?.textContent).toContain('Could not export'),
    )
    expect(adminFetch).toHaveBeenCalledWith(
      '/agent-connections/export',
      expect.objectContaining({
        body: JSON.stringify({ paths: ['/agent/products'] }),
      }),
    )
    const revoke = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === 'Revoke',
    )!
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 503 }))
    revoke.click()
    await vi.waitFor(() =>
      expect(root.querySelector('[role="alert"]')?.textContent).toContain('Reload this page'),
    )
    expect(root.textContent).toContain('old-connection')
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 204 }))
    revoke.click()
    await vi.waitFor(() => expect(root.textContent).not.toContain('old-connection'))
    expect(root.textContent).not.toContain('/agent/retired')
  } finally {
    app.unmount()
    root.remove()
  }
})

it('opens shift consent when enabled and revokes only the selected connection row', async () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    shiftAvailable: true,
    resources: [
      {
        path: '/agent/products',
        title: 'Products',
        available: true,
        connections: [
          {
            id: 'shift-connection',
            kind: 'read',
            expiresAt: '2026-11-30T14:22:00Z',
            shift: true,
          },
          { id: 'legacy-connection', kind: 'read', expiresAt: '2026-11-30T08:30:00Z' },
        ],
      },
    ],
  })
  app.mount(root)
  try {
    expect(root.querySelector('a[href="/agent-connections/shift"]')?.textContent).toContain(
      'Connect MCP for a shift',
    )
    const rows = root.querySelectorAll<HTMLLIElement>('li')
    expect(rows[0].textContent).toContain('Shift access')
    const first = rows[0].querySelector('button')!
    const second = rows[1].querySelector('button')!
    let resolve!: (response: Response) => void
    vi.mocked(adminFetch).mockReturnValueOnce(new Promise((finish) => (resolve = finish)))
    first.focus()
    first.click()
    await nextTick()
    expect(first.disabled).toBe(true)
    expect(second.disabled).toBe(false)
    resolve(new Response(null, { status: 204 }))
    await vi.waitFor(() => expect(document.activeElement).toBe(second))
    expect(root.textContent).not.toContain('shift-connection')
    expect(root.textContent).toContain('legacy-connection')
    expect(adminFetch).toHaveBeenLastCalledWith(
      '/agent-connections/revoke',
      expect.objectContaining({
        body: JSON.stringify({ path: '/agent/products', connectionId: 'shift-connection' }),
      }),
    )
  } finally {
    app.unmount()
    root.remove()
    vi.mocked(adminFetch).mockReset()
  }
})
