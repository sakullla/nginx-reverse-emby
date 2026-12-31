<template>
  <div class="notifications-page" data-testid="notifications-page">
    <ServiceReturnLink />
    <SettingsAlerts
      :embedded="false"
      :initial-service-id="initialServiceId"
      :initial-view="initialView"
      :initial-rule-id="initialRuleId"
      :initial-history="initialHistory"
      :incident-time="incidentTime"
      @update:history="applyQueryPatch"
      :initial-create-rule="initialCreateRule"
      @update:service-filter="handleServiceFilterChange"
      @update:rule-filter="handleRuleFilterChange"
      @update:view="handleViewChange"
      @consume:create="handleConsumeCreate"
    />
  </div>
</template>

<script setup>
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import { computed, nextTick, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { normalizeDeliveryFilters, normalizeViewMode } from '../components/alerts/alertModel.js'
import { logNodeId } from '../components/logs/logScope.js'
import { serviceTimeContext } from '../components/service/detail/serviceContext.js'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'

const route = useRoute()
const router = useRouter()

function normalizeQueryString(raw) {
  const val = Array.isArray(raw) ? raw[0] : raw
  return String(val ?? '').trim()
}

const initialServiceId = computed(() => normalizeQueryString(route?.query?.service_id))
const initialView = computed(() => normalizeQueryString(route?.query?.view))
const initialRuleId = computed(() => normalizeQueryString(route?.query?.rule_id))
const initialHistory = computed(() => normalizeDeliveryFilters(route?.query))
const incidentTime = computed(() => serviceTimeContext({
  since: route?.query?.since, until: route?.query?.until
}))
const initialCreateRule = computed(() => {
  const raw = normalizeQueryString(route?.query?.create).toLowerCase()
  return raw === '1' || raw === 'true'
})

let pendingPatch = null
let pendingPush = false
let flushScheduled = false
let unmounted = false

onBeforeUnmount(() => {
  unmounted = true
  pendingPatch = null
  pendingPush = false
  flushScheduled = false
})

// Start from known identifiers and time fields. A pasted URL may contain
// sensitive search text or request parameters that do not belong in history.
function historyQuery(query) {
  const { view, service_id, rule_id, create, agent_id, since, until, alert_at, alert_scope } = query
  const result = {
    view: normalizeViewMode(view),
    ...normalizeDeliveryFilters(query),
    ...serviceTimeContext({ since, until })
  }
  const alert = serviceTimeContext({ alert_at })
  if (alert.alert_at) result.alert_at = alert.alert_at
  const node = alert_scope === 'service' ? '' : logNodeId(agent_id)
  if (node) result.agent_id = node
  if (typeof service_id === 'string' && /^[1-9]\d*$/.test(service_id) && Number.isSafeInteger(Number(service_id))) {
    result.service_id = service_id
    // History changes must not turn an unknown event node into the current entry.
    const unknownNode = alert_scope === 'service' || (agent_id !== undefined && !node)
    if (unknownNode && (result.since || result.alert_at)) result.alert_scope = 'service'
  }
  if (typeof rule_id === 'string' && /^[\w.-]{1,128}$/.test(rule_id)) result.rule_id = rule_id
  if (create === '1' || create === 'true') result.create = create
  return Object.fromEntries(Object.entries(result).filter(([, value]) => value))
}

function flushPendingQueryPatch() {
  flushScheduled = false
  if (unmounted || !router || !route || !pendingPatch) {
    pendingPatch = null
    pendingPush = false
    return
  }
  const patch = pendingPatch
  const shouldPush = pendingPush
  pendingPatch = null
  pendingPush = false

  const nextQuery = historyQuery({ ...route.query, ...patch })
  if (Object.keys(route.query).length === Object.keys(nextQuery).length &&
    Object.keys(nextQuery).every(key => route.query[key] === nextQuery[key])) return
  const navigate = shouldPush && typeof router.push === 'function' ? router.push : router.replace
  if (typeof navigate === 'function') {
    navigate.call(router, { query: nextQuery }).catch(() => {})
  }
}

function applyQueryPatch(patch, { push = false } = {}) {
  if (unmounted || !router || !route || !patch || typeof patch !== 'object') return
  pendingPatch = { ...(pendingPatch || {}), ...patch }
  pendingPush = pendingPush || Boolean(push)
  if (!flushScheduled) {
    flushScheduled = true
    Promise.resolve().then(() => nextTick(flushPendingQueryPatch))
  }
}

function handleServiceFilterChange(nextServiceId) {
  // Service links imply the history tab. Make it explicit before the last
  // service chip disappears so the user stays on the list they cleared.
  const keepHistory = !nextServiceId && initialServiceId.value && !initialView.value
  applyQueryPatch({ service_id: nextServiceId, ...(keepHistory ? { view: 'deliveries' } : {}) })
}

function handleRuleFilterChange(nextRuleId) {
  applyQueryPatch({ rule_id: nextRuleId }, { push: false })
}

function handleViewChange(nextView, queryPatch = {}) {
  const extra = queryPatch && typeof queryPatch === 'object' ? queryPatch : {}
  const patch = {
    ...extra,
    view: nextView,
    create: ''
  }
  if (nextView !== 'deliveries' && !Object.prototype.hasOwnProperty.call(extra, 'rule_id')) {
    patch.rule_id = ''
  }
  if (nextView !== 'deliveries') Object.assign(patch, normalizeDeliveryFilters())
  applyQueryPatch(patch, { push: true })
}

function handleConsumeCreate() {
  if (!route?.query?.create) return
  applyQueryPatch({ view: 'rules', create: '' }, { push: false })
}
</script>

<style scoped>
.notifications-page {
  min-width: 0;
  width: 100%;
  box-sizing: border-box;
}

</style>
