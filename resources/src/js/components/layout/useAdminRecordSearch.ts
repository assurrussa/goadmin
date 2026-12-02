import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { usePage } from '@inertiajs/vue3'
import { adminFetch, sessionCoordinator } from '@/http'
import { useAuthUserStore } from '@/stores/authUser'
import { isLocalAdminMenuHref } from './useAdminNavigation'

type Status = 'idle' | 'loading' | 'ready' | 'partial' | 'unavailable' | 'hidden'

interface SearchItem {
  key: string
  title: string
  href: string
}

interface SearchGroup {
  providerKey: string
  title: { text: string; ru?: string; en?: string }
  status: 'ok' | 'unavailable'
  items: SearchItem[]
}

interface SearchResponse {
  groups: SearchGroup[]
  partial: boolean
}

function invalidSession(state: ReturnType<typeof sessionCoordinator.getState>) {
  return (
    state === 'session_changed' ||
    state === 'reauthentication_required' ||
    state === 'access_denied'
  )
}

export function useAdminRecordSearch(
  open: Ref<boolean>,
  query: Ref<string>,
  composing: Ref<boolean>,
) {
  const page = usePage()
  const auth = useAuthUserStore()
  const capable = computed(
    () =>
      (page.props.adminCapabilities as { recordSearch?: boolean } | undefined)?.recordSearch ===
      true,
  )
  const epoch = computed(
    () =>
      (page.props.adminSessionMaintenance as { sessionEpoch?: string } | undefined)?.sessionEpoch,
  )
  const preview = computed(() => {
    const policy = page.props.rolePreview as { roleId?: string; active?: boolean } | undefined
    return policy?.active ? String(policy.roleId ?? 'active') : ''
  })
  const sessionInvalid = ref(invalidSession(sessionCoordinator.getState()))
  const unsubscribe = sessionCoordinator.subscribe((state) => {
    sessionInvalid.value = invalidSession(state)
  })
  onBeforeUnmount(unsubscribe)

  const groups = ref<SearchGroup[]>([])
  const status = ref<Status>('idle')
  const enabled = computed(() => capable.value && auth.id != null && !sessionInvalid.value)

  watch(
    [open, query, composing, enabled, () => auth.id, epoch, preview],
    ([expanded, input, editing, allowed], _, onCleanup) => {
      groups.value = []
      status.value = 'idle'
      const term = input.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '')
      const length = Array.from(term).length
      if (!expanded || editing || !allowed || length < 2 || length > 128 || term.includes('\0'))
        return

      const controller = new AbortController()
      status.value = 'loading'
      const timer = setTimeout(() => void search(term, controller.signal), 250)
      onCleanup(() => {
        clearTimeout(timer)
        controller.abort()
      })
    },
    { flush: 'sync' },
  )

  async function search(term: string, signal: AbortSignal) {
    const fence = sessionCoordinator.commandFence()
    const current = () => {
      const currentFence = sessionCoordinator.commandFence()
      return (
        !signal.aborted &&
        currentFence.generation === fence.generation &&
        currentFence.epoch === fence.epoch
      )
    }

    try {
      const response = await adminFetch('/auth/navigation/search', {
        method: 'POST',
        headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: JSON.stringify({ query: term }),
        signal,
        handlesTransportFailure: true,
      })
      if (!current()) return
      if (!response.ok) {
        status.value = 'unavailable'
        return
      }
      const data: SearchResponse = await response.json()
      if (!current()) return
      if (!Array.isArray(data.groups) || typeof data.partial !== 'boolean') {
        status.value = 'unavailable'
        return
      }
      groups.value = data.groups
        .filter((group) => group.status === 'ok')
        .map((group) => ({
          ...group,
          items: group.items.filter((item) => isLocalAdminMenuHref(item.href)),
        }))
      if (data.partial) {
        status.value = groups.value.length ? 'partial' : 'unavailable'
        return
      }
      status.value = groups.value.length ? 'ready' : 'hidden'
    } catch {
      // adminFetch handles session recovery. A transport failure is local to search.
    } finally {
      // The session fence can advance without aborting this query. Ignore its
      // response but let it settle, provided the dialog still owns the query.
      if (!signal.aborted && status.value === 'loading') status.value = 'unavailable'
    }
  }

  return { enabled, groups, status }
}
