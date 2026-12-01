import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { adminFetch } from '@/http'
import { applyLocale } from '@/i18n'
import PermissionTemplates from './PermissionTemplates.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))

it.each([
  { mode: 'native', props: {}, url: '/agent-connections/templates' },
  {
    mode: 'remote',
    props: { transport: 'remote' },
    url: '/agent-connections/templates?transport=remote',
  },
])('refreshes and applies only unchanged permissions for $mode', async ({ props, url }) => {
  applyLocale('en')
  const onSelect = vi.fn()
  const resources = [
    {
      path: '/draft',
      operationId: 'catalog.draft',
      policy: 'delegated',
      version: '2',
      title: 'Edit draft',
    },
    { path: '/read', operationId: 'catalog.read', policy: 'read', version: '1', title: 'Read' },
    { path: '/new', operationId: 'catalog.new', policy: 'read', version: '1', title: 'New' },
  ]
  const initial = {
    id: 'my-template',
    name: 'Daily',
    operations: ['catalog.draft', 'catalog.read', 'outside'],
    changed: [],
    unavailable: 0,
  }
  const latest = {
    ...initial,
    operations: ['catalog.read', 'outside'],
    changed: ['catalog.draft'],
    unavailable: 1,
  }
  const http = vi.mocked(adminFetch)
  http.mockResolvedValueOnce(Response.json({ version: 1, templates: [initial] }))
  http.mockResolvedValueOnce(Response.json({ version: 1, templates: [latest] }))
  const root = document.createElement('div')
  const app = createApp(PermissionTemplates, { ...props, resources, selected: [], onSelect })
  try {
    app.mount(root)
    const details = root.querySelector('details')!
    details.open = true
    details.dispatchEvent(new Event('toggle'))
    await vi.waitFor(() => expect(root.querySelector('select')).not.toBeNull())
    const select = root.querySelector('select')!
    select.value = initial.id
    select.dispatchEvent(new Event('change'))
    await nextTick()
    const apply = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === 'Apply to selection',
    )!
    apply.click()
    await vi.waitFor(() => expect(onSelect).toHaveBeenCalledWith(['/read']))
    expect(root.textContent).toContain('Unavailable permissions skipped: 2')
    expect(root.textContent).toContain('Now runs without per-call confirmation.')
    expect(http.mock.calls.map(([url, options]) => [url, options?.method])).toEqual([
      [url, 'GET'],
      [url, 'GET'],
    ])
  } finally {
    app.unmount()
    http.mockReset()
  }
})
