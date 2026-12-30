<template>
  <div class="notifications-page" data-testid="notifications-page">
    <ServiceReturnLink />
    <SettingsAlerts
      :embedded="false"
      :initial-service-id="initialServiceId"
      :initial-view="initialView"
      :initial-rule-id="initialRuleId"
      :initial-history="initialHistory"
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
import { normalizeDeliveryFilters } from '../components/alerts/alertModel.js'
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

  const nextQuery = { ...(route.query || {}) }
  let changed = false
  for (const [key, rawVal] of Object.entries(patch)) {
    const nextVal = normalizeQueryString(rawVal)
    const currentVal = normalizeQueryString(nextQuery[key])
    if (nextVal) {
      if (currentVal !== nextVal) {
        nextQuery[key] = nextVal
        changed = true
      }
    } else if (Object.prototype.hasOwnProperty.call(nextQuery, key)) {
      delete nextQuery[key]
      changed = true
    }
  }
  if (!changed) return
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
  max-width: min(var(--page-max-width), 1200px);
  margin: 0 auto;
  width: 100%;
  box-sizing: border-box;
}

@media (max-width: 767px) {
  .notifications-page {
    max-width: 100%;
  }
}
</style>
