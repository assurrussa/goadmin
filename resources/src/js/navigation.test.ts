import { expect, it } from 'vitest'
import fixtures from '../../testdata/navigation-return.json'
import { navigationReturnHref, navigationSourceFromHref, withNavigationReturn } from './navigation'

it.each(fixtures)('normalizes the shared Go/TypeScript case: $name', (fixture) => {
  const { path, fallback, extraKeys, raw, want, repeat, count } = fixture
  const source = { path, fallback, queryKeys: ['page', 'search', ...(extraKeys ?? [])] }
  const input = raw + (repeat === undefined ? '' : repeat.repeat(count!))
  expect(navigationReturnHref(source, input)).toBe(want === raw ? input : want)
})

it('carries a valid source into a host-built target with query and hash', () => {
  const source = { path: '/reports/42', queryKeys: ['page'] }
  const href = withNavigationReturn('/detail?view=summary#heading', source, '/reports/42?page=2')
  expect(href).toBe('/detail?view=summary&returnTo=%2Freports%2F42%3Fpage%3D2#heading')
  expect(navigationReturnHref(source, navigationSourceFromHref(href))).toBe('/reports/42?page=2')
  expect(withNavigationReturn('/detail', source, '/other?page=2')).toBe('/detail')
  expect(navigationSourceFromHref('/detail?returnTo=%2Freports&returnTo=%2Fwrong')).toBeNull()
  expect(navigationSourceFromHref('/detail?returnTo=%2Freports%3Fsearch%3D%C0')).toBeNull()
})
