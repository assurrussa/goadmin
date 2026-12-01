import { Eye, Pencil, TriangleAlert } from 'lucide-vue-next'

export type OperationPolicy = 'read' | 'confirmed' | 'delegated'

export function operationPolicy(operation: { policy?: OperationPolicy; confirmed?: boolean }) {
  return operation.policy ?? (operation.confirmed ? 'confirmed' : 'read')
}

const groupLabels = new Map([
  ['products', 'Products'],
  ['product-events', 'Products'],
  ['requests', 'Requests'],
])

export function operationGroupLabel(group?: string, operationId?: string) {
  // Display aliases preserve the server's operation identities and permissions.
  if (operationId === 'starter.product-unpublish') return 'Products'
  const name = group?.trim()
  return name && (groupLabels.get(name.toLowerCase()) ?? name)
}

export const operationAppearance = {
  read: { icon: Eye, tone: 'bg-info/10 text-info', label: 'Read access' },
  confirmed: {
    icon: TriangleAlert,
    tone: 'bg-warning/10 text-warning',
    label: 'Operator-confirmed action',
  },
  delegated: {
    icon: Pencil,
    tone: 'bg-error/10 text-error',
    label: 'Changes without per-action confirmation',
  },
} as const
