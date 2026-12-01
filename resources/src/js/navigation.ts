/** A particular host-owned page and the scalar URL parameters that describe its view. */
export interface NavigationSource {
  path: string
  queryKeys: readonly string[]
  fallback?: string
}

const origin = 'https://goadmin.invalid'
const returnKey = 'returnTo'
const maxHrefBytes = 4096
const invalidText = /[\u0000-\u001f\u007f\ud800-\udfff]/u

function validPath(path: string): boolean {
  return (
    path.startsWith('/') &&
    !path.includes('//') &&
    path.split('/').every((raw) => {
      const segment = decodeURIComponent(raw)
      return (
        !invalidText.test(segment) &&
        segment !== '.' &&
        segment !== '..' &&
        !/[/\\%]/.test(segment) &&
        !/[ \\?#]/.test(raw)
      )
    })
  )
}

function decodeParameter(part: string): [string, string] {
  const equals = part.indexOf('=')
  const key = equals < 0 ? part : part.slice(0, equals)
  const value = equals < 0 ? '' : part.slice(equals + 1)
  return [
    decodeURIComponent(key.replaceAll('+', ' ')),
    decodeURIComponent(value.replaceAll('+', ' ')),
  ]
}

function normalize(source: NavigationSource, raw: string | null | undefined): string | undefined {
  if (!raw) return
  const beforeFragment = raw.indexOf('#')
  const value = beforeFragment < 0 ? raw : raw.slice(0, beforeFragment)
  const question = value.indexOf('?')
  const path = question < 0 ? value : value.slice(0, question)
  const query = question < 0 ? '' : value.slice(question + 1)
  if (path !== source.path || query.includes(';')) return
  try {
    if (!validPath(path)) return
    const params = new URLSearchParams()
    for (const part of query.split('&')) {
      if (!part) continue
      const [key, val] = decodeParameter(part)
      if (invalidText.test(key) || invalidText.test(val)) return
      if (!source.queryKeys.includes(key)) continue
      if (params.has(key)) return
      params.append(key, val)
    }
    const href = params.size ? `${path}?${params}` : path
    if (new TextEncoder().encode(href).length <= maxHrefBytes) return href
  } catch {
    // Unparseable percent encoding or malformed text cannot be carried forward.
  }
}

/** Read the carried source from the URL of the current page. */
export function navigationSourceFromHref(href: string): string | null {
  try {
    let source: string | null = null
    for (const part of new URL(href, origin).search.slice(1).split('&')) {
      const [key, value] = decodeParameter(part)
      if (key !== returnKey) continue
      if (source !== null || invalidText.test(value)) return null
      source = value
    }
    return source
  } catch {
    return null
  }
}

/** Normalize an originating location or use the canonical fallback. */
export function navigationReturnHref(
  source: NavigationSource,
  raw: string | null | undefined,
): string {
  return normalize(source, raw) ?? (source.fallback || source.path)
}

/** Carry a validated source to a local href built by the host application. */
export function withNavigationReturn(
  target: string,
  source: NavigationSource,
  raw: string | null | undefined,
): string {
  const href = normalize(source, raw)
  if (href === undefined || href === (source.fallback || source.path)) return target
  const index = target.indexOf('#')
  const path = index < 0 ? target : target.slice(0, index)
  const fragment = index < 0 ? '' : target.slice(index)
  const params = new URLSearchParams({ [returnKey]: href })
  return `${path}${path.includes('?') ? '&' : '?'}${params}${fragment}`
}
