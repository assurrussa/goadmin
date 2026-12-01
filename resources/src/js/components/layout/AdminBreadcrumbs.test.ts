import { beforeEach, expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import AdminBreadcrumbs from './AdminBreadcrumbs.vue'

const page = vi.hoisted(() => ({
  props: {
    adminBreadcrumbs: [] as { name: string; href?: string }[],
    recordBreadcrumb: {
      path: '/requests',
      href: '/requests?status=approved&page=2',
      label: 'View',
    },
  },
}))

vi.mock('@inertiajs/vue3', async () => {
  const { h } = await import('vue')
  return {
    usePage: () => page,
    Link: {
      setup:
        (_: unknown, { slots }: { slots: { default?: () => never } }) =>
        () =>
          h('a', slots.default?.()),
    },
  }
})
vi.mock('@/i18n', () => ({ t: (name: string) => name }))

function renderTrail() {
  const root = document.createElement('div')
  const app = createApp(AdminBreadcrumbs)
  app.mount(root)
  return { root, unmount: () => app.unmount() }
}

beforeEach(() => {
  page.props.adminBreadcrumbs = [{ name: 'Home', href: '/' }]
})

it('restores the selection for a menu link with a trailing slash and default query', () => {
  page.props.adminBreadcrumbs.push({ name: 'Requests', href: '/requests/?status=pending' })
  const { root, unmount } = renderTrail()
  try {
    expect(root.querySelector('a[href^="/requests"]')?.getAttribute('href')).toBe(
      '/requests?status=approved&page=2',
    )
    expect(root.textContent).toContain('View')
  } finally {
    unmount()
  }
})

it('keeps the existing trail when the server has omitted the source', () => {
  page.props.adminBreadcrumbs.push({ name: 'Other' })
  const { root, unmount } = renderTrail()
  try {
    expect(root.querySelector('a[href^="/requests"]')).toBeNull()
    expect(root.textContent).not.toContain('View')
  } finally {
    unmount()
  }
})
