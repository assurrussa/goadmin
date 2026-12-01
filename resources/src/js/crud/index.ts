import { markRaw, type Component } from 'vue'
import { recordListHref } from '@/composables/useRecordNavigation'
import { navigationReturnHref, navigationSourceFromHref, withNavigationReturn } from '@/navigation'

export interface CrudField {
  description?: string
  key: string
  label: string
  type: 'text' | 'textarea' | 'number' | 'boolean' | 'date' | 'select' | 'custom' | 'image'
  read: boolean
  create: boolean
  update: boolean
  required?: boolean
  maxLength?: number
  minimum?: number
  options?: Array<{ value: string | number; label: string }>
  component?: string
}
export type CrudValue = string | number | boolean | null
export function crudValue(value: unknown): CrudValue {
  return typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean'
    ? value
    : null
}
export interface CrudFieldProps {
  field: CrudField
  modelValue: CrudValue
  error?: string
  disabled: boolean
  readonly: boolean
}
export interface CrudResource {
  description?: string
  key: string
  basePath: string
  title: string
  fields: CrudField[]
  actions: CrudAction[]
  returnToFilter?: boolean
  returnQueryKeys?: readonly string[]
  serverValidateActionParams?: boolean
}
export interface CrudAction {
  description?: string
  key: string
  label: string
  confirmation?: string
  params?: Array<{
    description?: string
    key: string
    label: string
    type: 'text' | 'textarea'
    required?: boolean
    trimSpace?: boolean
    maxLength?: number
  }>
}
export interface CrudViewRecord {
  id: string
  revision?: string
  data: Record<string, unknown>
  actions?: string[]
}
export interface CrudRecord extends CrudViewRecord {
  revision: string
}
export interface CrudPermissions {
  create: boolean
  update: boolean
  delete: boolean
}
const fields = new Map<string, Component<CrudFieldProps>>()
/** Register in AdminExtension.install. Keys are owned by the matching client extension. */
export function registerCrudField(key: string, component: Component<CrudFieldProps>): () => void {
  if (!/^[a-z][a-z0-9._-]*\/[a-z][a-z0-9._-]*$/.test(key) || fields.has(key))
    throw new Error(`Invalid or duplicate CRUD field: ${key}`)
  const value = markRaw(component)
  fields.set(key, value)
  return () => {
    if (fields.get(key) === value) fields.delete(key)
  }
}
export function resolveCrudField(key: string | undefined) {
  return key ? fields.get(key) : undefined
}
export function crudListHref(
  basePath: string,
  source: string | null,
  returnToFilter = false,
  queryKeys?: readonly string[],
): string {
  if (queryKeys) return navigationReturnHref({ path: basePath, queryKeys }, source)
  // Older GoAdmin pages may still be present in browser history after an upgrade.
  return recordListHref(basePath, source, returnToFilter)
}

export function crudReturnHref(
  basePath: string,
  pageURL: string,
  returnToFilter = false,
  queryKeys?: readonly string[],
): string {
  return crudListHref(basePath, navigationSourceFromHref(pageURL), returnToFilter, queryKeys)
}

export function crudRecordHref(
  basePath: string,
  id: string,
  edit = false,
  returnTo = basePath,
  returnToFilter = false,
  queryKeys?: readonly string[],
): string {
  const target = `${basePath}/records/${encodeURIComponent(id)}${edit ? '/edit' : ''}`
  if (queryKeys) return withNavigationReturn(target, { path: basePath, queryKeys }, returnTo)
  const source = recordListHref(basePath, returnTo, returnToFilter)
  return source === basePath ? target : `${target}?${new URLSearchParams({ returnTo: source })}`
}

export function withCrudDetailOrigin(href: string): string {
  return `${href}${href.includes('?') ? '&' : '?'}editFrom=detail`
}

export function hasCrudDetailOrigin(href: string): boolean {
  const values = new URL(href, 'https://goadmin.invalid').searchParams.getAll('editFrom')
  return values.length === 1 && values[0] === 'detail'
}
export function crudDisplay(field: CrudField, value: unknown): string {
  if (value === null || value === undefined) return '—'
  const option = field.options?.find((option) => String(option.value) === String(value))
  if (option) return option.label
  if (typeof value === 'object') return '—'
  return String(value)
}
