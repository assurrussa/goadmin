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
    expect(root.textContent).toContain('Access unavailable')
    expect(root.querySelector('a[href="/agent/products/connect"]')).not.toBeNull()
    expect(root.querySelector('a[href="/agent/retired/connect"]')).toBeNull()
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 503 }))
    revoke.click()
    await vi.waitFor(() =>
      expect(root.querySelector('[role="alert"]')?.textContent).toContain('Reload this page'),
    )
    expect(root.querySelector('time')?.dateTime).toBe('2026-11-29T14:22:00Z')
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 204 }))
    revoke.click()
    await vi.waitFor(() => expect(root.querySelector('time')).toBeNull())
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
    expect(rows[1].textContent).toContain('Individual access')
    expect(rows[0].textContent).toContain('shift-connection')
    expect(rows[1].textContent).toContain('legacy-connection')
    expect(root.textContent).toContain('Shift access lasts up to 8 hours')
    expect(root.textContent).not.toContain('15 minutes')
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
    expect(root.querySelectorAll('time')).toHaveLength(1)
    expect(root.querySelector('time')?.dateTime).toBe('2026-11-30T08:30:00Z')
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

it('shows and revokes a durable OAuth connection without offering stdio export', async () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    resources: [
      {
        path: '/mcp',
        title: 'Remote MCP',
        remote: true,
        available: false,
        connections: [{ id: 'remote-grant', kind: 'oauth', expiresAt: '2026-12-01T12:00:00Z' }],
      },
    ],
  })
  app.mount(root)
  try {
    expect(root.textContent).toContain('Remote MCP')
    expect(root.textContent).toContain('OAuth')
    expect(root.textContent).not.toContain('Access unavailable')
    expect(root.querySelector('[role="checkbox"]')).toBeNull()
    expect(root.querySelector('time')?.dateTime).toBe('2026-12-01T12:00:00Z')
    const revoke = [...root.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Revoke',
    )!
    vi.mocked(adminFetch).mockResolvedValueOnce(new Response(null, { status: 204 }))
    revoke.click()
    await vi.waitFor(() => expect(root.querySelector('time')).toBeNull())
    expect(adminFetch).toHaveBeenLastCalledWith(
      '/agent-connections/revoke',
      expect.objectContaining({
        body: JSON.stringify({ path: '/mcp', connectionId: 'remote-grant' }),
      }),
    )
  } finally {
    app.unmount()
    root.remove()
    vi.mocked(adminFetch).mockReset()
  }
})

it('explains how to start a Remote connection before the first grant', () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    resources: [],
    remoteURL: 'https://admin.example.test/mcp',
  })
  app.mount(root)
  try {
    expect(root.textContent).toContain('MCP client that supports Streamable HTTP and OAuth')
    expect(root.textContent).toContain('A registered client opens GoAdmin for consent.')
    expect(root.querySelector('code')?.textContent).toBe('https://admin.example.test/mcp')
    expect(root.textContent).not.toContain('No connections available.')
    expect(root.querySelector('[role="checkbox"]')).toBeNull()
  } finally {
    app.unmount()
    root.remove()
  }
})

it('groups operations and exposes distinct access routes and named policy icons', () => {
  applyLocale('ru')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const resources = [
    { path: '/agent/products', title: 'Catalog list', group: 'products', policy: 'read' },
    {
      path: '/agent/product-events',
      title: 'Journal',
      group: 'product-events',
      description: 'Journal description.',
      policy: 'read',
    },
    {
      path: '/agent/product-unpublish',
      title: 'Unpublish',
      operationId: 'starter.product-unpublish',
      group: 'starter',
      policy: 'confirmed',
    },
    {
      path: '/agent/products-edit',
      title: 'Edit draft',
      group: 'Products',
      policy: 'delegated',
      tools: [{ name: 'edit_draft', description: 'Internal tool' }],
    },
    { path: '/agent/requests', title: 'Read requests', group: 'requests' },
    { path: '/agent/logs', title: 'Audit log', group: 'Host operations' },
  ].map((card) => ({ ...card, available: true, connections: [] }))
  const app = createApp(Connections, { resources, shiftAvailable: true })
  app.mount(root)
  try {
    const groups = [...root.querySelectorAll('[role="group"]')]
    expect(groups.map((group) => group.firstElementChild?.textContent?.trim())).toEqual([
      'Товары',
      'Заявки',
      'Host operations',
    ])
    expect(
      [...groups[0].querySelectorAll('h2')].map((heading) => heading.textContent?.trim()),
    ).toEqual(['Catalog list', 'Journal', 'Unpublish', 'Edit draft'])
    expect(groups[0].textContent).toContain('Journal description.')
    expect(
      groups[0].querySelector('button[aria-label="Действие с подтверждением оператора"]'),
    ).not.toBeNull()
    expect(
      groups[0].querySelector('button[aria-label="Изменения без подтверждения каждого действия"]'),
    ).not.toBeNull()
    expect(groups[0].querySelector('button[aria-label="Доступ для чтения"]')).not.toBeNull()
    expect(groups[0].querySelector('a[href="/agent/product-unpublish/connect"]')).not.toBeNull()
    expect(groups[0].querySelector('a[href="/agent/products-edit/connect"]')).toBeNull()
    const delegatedRow = groups[0].querySelector('section[aria-labelledby$="products-edit"]')
    expect(delegatedRow?.querySelector('a[href="/agent-connections/shift"]')).not.toBeNull()
    expect(delegatedRow?.querySelector('[role="checkbox"]')?.getAttribute('aria-label')).toBe(
      'Добавить «Edit draft» в конфигурацию',
    )
    expect(groups[0].textContent).not.toContain('edit_draft')
    expect(root.querySelectorAll('[role="checkbox"]')).toHaveLength(resources.length)
  } finally {
    app.unmount()
    root.remove()
    applyLocale('en')
  }
})

it('keeps permission details in the dialog and exposes the individual connection in the row', async () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    shiftAvailable: true,
    resources: [
      {
        path: '/agent/products',
        title: 'Products',
        description: 'Read your products.',
        available: true,
        permissions: ['products:read'],
        tools: [{ name: 'search_products', description: 'Search products.', fields: ['id'] }],
        connections: [],
      },
      {
        path: '/agent/requests',
        title: 'Requests',
        available: true,
        permissions: ['requests:read'],
        connections: [],
      },
    ],
  })
  app.mount(root)
  try {
    expect(root.textContent).not.toContain('products:read')
    expect(root.textContent).not.toContain('search_products')
    expect(
      root.querySelector('a[href="/agent/products/connect"]')?.getAttribute('aria-label'),
    ).toBe('Connect Products individually')
    const trigger = root.querySelector<HTMLButtonElement>(
      'button[aria-label="Details for Products"]',
    )!
    trigger.focus()
    trigger.click()
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).not.toBeNull())
    const dialog = document.querySelector('[role="dialog"]')!
    const scrollRegion = dialog.querySelector('[tabindex="0"]')
    expect(dialog.textContent).toContain('Read your products.')
    expect(scrollRegion?.textContent).toContain('Read your products.')
    expect(scrollRegion?.querySelector('h2')?.textContent).toContain('Products')
    await vi.waitFor(() => expect(document.activeElement).toBe(scrollRegion))
    expect(dialog.textContent).toContain('products:read')
    expect(dialog.textContent).toContain('search_products')
    expect(dialog.textContent).toContain('15 minutes')
    expect(dialog.textContent).not.toContain('requests:read')
    expect(dialog.textContent).toContain('Read access')
    expect(dialog.querySelector('a[href="/agent/products/connect"]')).toBeNull()
    dialog.querySelector<HTMLButtonElement>('button[data-part="close"]')!.click()
    await vi.waitFor(() => {
      expect(document.querySelector('[role="dialog"]')).toBeNull()
      expect(document.activeElement).toBe(trigger)
    })
  } finally {
    app.unmount()
    root.remove()
  }
})

it('identifies each resource when one shift grants connections with the same expiry', () => {
  applyLocale('en')
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(Connections, {
    shiftAvailable: true,
    resources: [
      { path: '/agent/products', title: 'Products' },
      { path: '/agent/requests', title: 'Requests' },
    ].map((resource) => ({
      ...resource,
      available: true,
      connections: [
        { id: resource.title, kind: 'read', expiresAt: '2026-11-30T14:22:00Z', shift: true },
      ],
    })),
  })
  app.mount(root)
  try {
    const descriptions = [...root.querySelectorAll('button')]
      .filter((button) => button.textContent?.trim() === 'Revoke')
      .map((button) =>
        button
          .getAttribute('aria-describedby')
          ?.split(' ')
          .map((id) => document.getElementById(id)?.textContent?.trim()),
      )
    expect(descriptions).toHaveLength(2)
    expect(descriptions[0]?.[0]).toBe('Products')
    expect(descriptions[1]?.[0]).toBe('Requests')
    expect(descriptions[0]?.[1]).toBe(descriptions[1]?.[1])
  } finally {
    app.unmount()
    root.remove()
  }
})
