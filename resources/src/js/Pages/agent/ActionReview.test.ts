import { expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import { adminFetch } from '@/http'
import ActionReview from './ActionReview.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

it('checks the original review using a GET link after loss of the decision response', async () => {
  const root = document.createElement('div')
  const requestID = '00000000-0000-4000-8000-000000000001'
  const path = '/agent/archive/requests/' + requestID
  const app = createApp(ActionReview, {
    title: 'Archive report',
    description: 'Archive this report',
    confirmLabel: 'Archive',
    path,
    requestID,
    status: 'pending',
    expiresAt: '2030-01-01T01:00:00Z',
    recordID: '12',
    revision: 'v1',
    fields: [{ label: 'Title', value: 'Monthly report' }],
    result: null,
  })
  app.mount(root)
  try {
    vi.mocked(adminFetch).mockRejectedValueOnce(new Error('lost response'))
    root.querySelector('button')!.click()
    await vi.waitFor(() => expect(root.querySelector('[role="alert"]')).not.toBeNull())
    expect(root.querySelector('a')?.getAttribute('href')).toBe(path)
    expect(root.querySelector('button')).toBeNull()
    expect(adminFetch).toHaveBeenCalledTimes(1)
    expect(adminFetch).toHaveBeenCalledWith(path, expect.objectContaining({ method: 'POST' }))
  } finally {
    app.unmount()
    vi.mocked(adminFetch).mockReset()
  }
})
