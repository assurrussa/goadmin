import { expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { router } from '@inertiajs/vue3'
import { adminFetch } from '@/http'
import { registerTranslations } from '@/i18n'
import ActionReview from './ActionReview.vue'

vi.mock('@/http', () => ({ adminFetch: vi.fn() }))
vi.mock('@/components/layout/AppHead.vue', () => ({ default: () => null }))

it('keeps the original review reachable across failed lookups and installs the verified GET result', async () => {
  const root = document.createElement('div')
  const requestID = '00000000-0000-4000-8000-000000000001'
  const path = '/agent/archive/requests/' + requestID
  const props = {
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
  }
  const app = createApp(ActionReview, props)
  const replace = vi.spyOn(router, 'replace').mockImplementation(() => {})
  app.mount(root)
  try {
    vi.mocked(adminFetch).mockRejectedValueOnce(new Error('lost response'))
    root.querySelector('button')!.click()
    await vi.waitFor(() => expect(root.querySelector('[role="alert"]')).not.toBeNull())
    expect(root.querySelector('a')?.getAttribute('href')).toBe(path)
    expect(root.querySelector('button')).toBeNull()
    expect(adminFetch).toHaveBeenCalledTimes(1)
    expect(adminFetch).toHaveBeenCalledWith(path, expect.objectContaining({ method: 'POST' }))

    const link = root.querySelector('a')!
    const modified = new MouseEvent('click', { ctrlKey: true, cancelable: true })
    const observeNativeClick = vi.fn((event: Event) => {
      expect(event.defaultPrevented).toBe(false)
      event.preventDefault()
    })
    link.addEventListener('click', observeNativeClick, { once: true })
    link.dispatchEvent(modified)
    expect(observeNativeClick).toHaveBeenCalledOnce()
    expect(adminFetch).toHaveBeenCalledTimes(1)

    function pageResponse(pageProps: Record<string, unknown>) {
      return Response.json(
        { component: 'agent/ActionReview', props: pageProps },
        { headers: { 'X-Inertia': 'true' } },
      )
    }
    const terminal = { ...props, status: 'succeeded', result: { event: '73' } }
    vi.mocked(adminFetch)
      .mockResolvedValueOnce(new Response('upstream unavailable', { status: 503 }))
      .mockRejectedValueOnce(new TypeError('offline'))
      .mockResolvedValueOnce(pageResponse({ ...props, requestID: 'another-request' }))
      .mockResolvedValueOnce(pageResponse(terminal))
    for (let n = 0; n < 3; n++) {
      link.click()
      await nextTick()
      await vi.waitFor(() => expect(link.getAttribute('aria-busy')).toBe('false'))
      expect(root.textContent).toContain(requestID)
      expect(root.querySelector('[role="alert"]')).not.toBeNull()
      expect(root.querySelector('a')).toBe(link)
      expect(replace).not.toHaveBeenCalled()
    }
    link.click()
    await vi.waitFor(() =>
      expect(replace).toHaveBeenCalledWith({
        component: 'agent/ActionReview',
        url: path,
        props: terminal,
      }),
    )
    expect(
      vi.mocked(adminFetch).mock.calls.map(([url, options]) => [url, options?.method]),
    ).toEqual(['POST', 'GET', 'GET', 'GET', 'GET'].map((method) => [path, method]))
  } finally {
    replace.mockRestore()
    app.unmount()
    vi.mocked(adminFetch).mockReset()
  }
})

it('distinguishes the proposed change and a declined proposal from success', async () => {
  registerTranslations({
    en: { 'Review fixture translation key': 'Localized review state' },
    ru: { 'Review fixture translation key': 'Localized review state' },
  })
  const root = document.createElement('div')
  document.body.append(root)
  const requestID = '00000000-0000-4000-8000-000000000001'
  const app = createApp(ActionReview, {
    title: 'Request approval',
    description: 'Approve a request',
    confirmLabel: 'Approve request',
    path: '/agent/request-approve/requests/' + requestID,
    requestID,
    status: 'pending',
    expiresAt: '2030-01-01T01:00:00Z',
    recordID: '12',
    revision: '1',
    fields: [{ label: 'Request subject', value: '<script>Untrusted subject</script>' }],
    changes: [
      { label: 'Status', before: 'Pending', after: 'Approved' },
      { label: 'Literal title', before: 'Review fixture translation key', after: 'Other title' },
      {
        label: 'Translated status',
        before: 'Open',
        after: 'Review fixture translation key',
        translateValues: true,
      },
    ],
    result: null,
  })
  app.mount(root)
  try {
    expect(root.textContent).toContain('<script>Untrusted subject</script>')
    expect(root.querySelector('script')).toBeNull()
    expect(root.textContent).toContain('Pending')
    expect(root.textContent).toContain('Approved')
    const changes = Object.fromEntries(
      Array.from(root.querySelectorAll('dt')).map((label) => [
        label.textContent!,
        label.nextElementSibling?.textContent,
      ]),
    )
    expect(changes['Literal title']).toContain('Review fixture translation key')
    expect(changes['Literal title']).not.toContain('Localized review state')
    expect(changes['Translated status']).toContain('Localized review state')
    expect(root.querySelector('a')).toBeNull()
    vi.mocked(adminFetch).mockResolvedValueOnce(
      Response.json({
        request_id: requestID,
        status: 'declined',
        parentLink: { href: '/requests', label: 'Back to requests' },
        receiptLink: { href: '/journal', label: 'Journal' },
      }),
    )
    const decline = root.querySelectorAll('button')[1]!
    decline.focus()
    decline.click()
    await vi.waitFor(() => {
      expect(root.querySelector('a')?.getAttribute('href')).toBe('/requests')
      expect(document.activeElement).toBe(root.querySelector('[role="status"]'))
    })
    expect(root.querySelector('a[href="/journal"]')).toBeNull()
    expect(root.querySelector('button')).toBeNull()
    expect(vi.mocked(adminFetch).mock.calls[0]?.[1]?.body).toBe('{"decision":"decline"}')
  } finally {
    app.unmount()
    root.remove()
    vi.mocked(adminFetch).mockReset()
  }
})
