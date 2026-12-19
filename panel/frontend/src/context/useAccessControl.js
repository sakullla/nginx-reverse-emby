import { computed, readonly, ref } from 'vue'
import { fetchCurrentActor } from '../api/access'
import { credentialVersion, onCredentialIdentityChange } from '../api/authState'
import { locale } from '../i18n/index.js'

const actor = ref(null)
const loading = ref(false)
const loadError = ref(null)
// actorRequest orders refreshes (the latest one owns `loading`); actorEpoch
// changes when the actor is cleared or the identity changes, dropping every
// result still in flight.
let actorRequest = 0
let actorEpoch = 0

/**
 * /auth/me is one shared query: every caller of refreshActor (Sidebar,
 * BottomNav, plugin pages) reads the same ['auth','me'] cache entry, so a
 * page load sends one request and concurrent callers share it. The query
 * client is bound by main.js; the credential identity boundary clears it.
 */
export const CURRENT_ACTOR_QUERY_KEY = Object.freeze(['auth', 'me'])
export const CURRENT_ACTOR_STALE_MS = 30_000
let actorQueryClient = null
let inflightActor = null

export function bindAccessControlQueryClient(queryClient) {
  actorQueryClient = queryClient || null
}

export const currentActorQuery = Object.freeze({
  queryKey: CURRENT_ACTOR_QUERY_KEY,
  queryFn: () => fetchCurrentActor(),
  staleTime: CURRENT_ACTOR_STALE_MS,
  retry: false
})

function loadCurrentActor(force) {
  if (actorQueryClient) {
    return actorQueryClient.fetchQuery(force ? { ...currentActorQuery, staleTime: 0 } : currentActorQuery)
  }
  // No query client (unit tests): still share one in-flight request.
  if (!inflightActor) {
    inflightActor = Promise.resolve()
      .then(() => fetchCurrentActor())
      .finally(() => {
        inflightActor = null
      })
  }
  return inflightActor
}

onCredentialIdentityChange(() => {
  inflightActor = null
  actorEpoch += 1
  actorRequest += 1
  actor.value = null
  loading.value = false
  loadError.value = null
})

// Retired overview cards. None of these keep a product-surface path.
export const accessNavigation = Object.freeze([
  { id: 'users', label: '用户', permission: 'access.manage' },
  { id: 'roles', label: '角色', permission: 'access.manage' },
  { id: 'resource-groups', label: '资源组', permission: 'resource.read' },
  { id: 'quotas', label: '配额', permission: 'resource.read' },
  { id: 'secrets', label: '凭据', permission: 'secret.metadata.read' },
  { id: 'audit', label: '审计', permission: 'audit.read' }
])

// Retired sidebar/mobile group. Children stay empty so leftover consumers insert nothing.
export const accessManagementNavigation = Object.freeze({
  id: 'users-and-resources',
  label: '用户与资源管理',
  children: Object.freeze([])
})

export const MIN_PASSWORD_LENGTH = 10

export function actorHasPermission(actor, permission) {
  const permissions = new Set(actor?.permissions || [])
  return permissions.has('*') || permissions.has(permission)
}

export function visibleAccessManagementNavForActor() {
  return null
}

export function accessNavForSession() {
  return null
}

export function isAccessManagementChildActive(item, route) {
  if (!item || !route) return false
  if (item.routeName && route.name === item.routeName) return true
  return Boolean(item.path) && route.path === item.path
}

export function isBootstrapActor(actor) {
  return Boolean(actor?.bootstrap)
}

export function canChangeOwnPassword(actor) {
  return Boolean(actor) && !isBootstrapActor(actor)
}

export function shouldShowFirstAdminSetup(actor, users) {
  if (!actorHasPermission(actor, 'access.manage')) return false
  return !Array.isArray(users) || users.length === 0
}

export function shouldPromptLeaveBootstrap(actor, users) {
  return isBootstrapActor(actor) && Array.isArray(users) && users.length > 0
}

export function validateOwnPasswordChange(input = {}) {
  if (!canChangeOwnPassword(input.actor)) {
    return { ok: false, code: 'permission_denied', fields: {} }
  }
  const fields = {}
  const current = String(input.current_password ?? '')
  const next = String(input.new_password ?? '')
  const confirm = input.confirm_password
  if (!current) fields.current_password = 'current password is required'
  if (next.length < MIN_PASSWORD_LENGTH) {
    fields.new_password = `password must be at least ${MIN_PASSWORD_LENGTH} characters`
  }
  if (confirm !== undefined && confirm !== next) fields.confirm_password = 'passwords do not match'
  return Object.keys(fields).length ? { ok: false, fields } : { ok: true, fields: {} }
}

export function filterPluginDetailForActor(detail, currentActor) {
  if (!detail || typeof detail !== 'object') return null
  const permissions = new Set(currentActor?.permissions || [])
  if (permissions.has('*')) return detail
  const visibleGroups = new Set(currentActor?.visible_resource_groups || [])
  const instances = (detail.instances || []).filter((instance) => visibleGroups.has(instance.resource_group_id))
  const instanceIDs = new Set(instances.map((instance) => instance.id))
  return {
    ...detail,
    instances,
    agent_statuses: (detail.agent_statuses || []).filter((status) => instanceIDs.has(status.instance_id))
  }
}

export function visibleResourceGroupsForActor(groups, currentActor) {
  const list = Array.isArray(groups) ? groups.filter((group) => group && typeof group === 'object' && group.id) : []
  const permissions = new Set(currentActor?.permissions || [])
  if (permissions.has('*')) return list
  const visibleGroups = new Set(currentActor?.visible_resource_groups || [])
  return list.filter((group) => visibleGroups.has(group.id))
}

export function pickDefaultResourceGroupID(groups) {
  const list = Array.isArray(groups) ? groups.filter((group) => group && group.id) : []
  if (list.some((group) => group.id === 'default')) return 'default'
  return list[0]?.id || ''
}

export function resourceGroupDisplayName(group) {
  if (!group || typeof group !== 'object') return ''
  if (group.id === 'default' && (!group.name || group.name === 'default')) {
    return locale.value === 'en-US' ? 'Default Group' : '默认组'
  }
  return group.name || group.id
}

const STOCK_DEFAULT_DESCRIPTIONS = new Set([
  '',
  'default',
  'resources not explicitly assigned to another group'
])

export function resourceGroupDisplayDescription(group) {
  if (!group || typeof group !== 'object') return ''
  const description = String(group.description || '').trim()
  if (group.id === 'default' && STOCK_DEFAULT_DESCRIPTIONS.has(description.toLowerCase())) {
    return locale.value === 'en-US' ? 'Resources not explicitly assigned to another group' : '未另行指定的资源'
  }
  return description
}

export function useAccessControl() {
  const permissionSet = computed(() => new Set(actor.value?.permissions || []))
  const can = (permission) => permissionSet.value.has('*') || permissionSet.value.has(permission)
  const canAccessGroup = (groupID) => can('*') || (actor.value?.visible_resource_groups || []).includes(groupID)
  const visibleNavigation = computed(() => accessNavigation.filter((item) => can(item.permission)))
  const visibleAccessManagement = computed(() => accessNavForSession(actor.value))
  const isBootstrap = computed(() => isBootstrapActor(actor.value))
  const canChangePassword = computed(() => canChangeOwnPassword(actor.value))

  /**
   * Load the current actor through the shared ['auth','me'] query. A fresh
   * cached value is reused; pass { force: true } to bypass the cache (for
   * example after the actor's own rights changed).
   */
  async function refreshActor({ force = false } = {}) {
    const request = ++actorRequest
    const epoch = actorEpoch
    const generation = credentialVersion.value
    const current = () => epoch === actorEpoch && generation === credentialVersion.value
    loading.value = true
    loadError.value = null
    try {
      const nextActor = await loadCurrentActor(force)
      if (!current()) return null
      // Concurrent callers share one request, so each of them gets the actor.
      actor.value = nextActor
      return actor.value
    } catch (error) {
      if (!current()) return null
      actor.value = null
      loadError.value = error
      throw error
    } finally {
      if (request === actorRequest && current()) loading.value = false
    }
  }

  function clearActor() {
    actorEpoch += 1
    actorRequest += 1
    actor.value = null
    loading.value = false
    loadError.value = null
  }

  return {
    actor: readonly(actor),
    loading: readonly(loading),
    error: readonly(loadError),
    can,
    canAccessGroup,
    visibleNavigation,
    visibleAccessManagement,
    isBootstrap,
    canChangePassword,
    refreshActor,
    clearActor
  }
}
