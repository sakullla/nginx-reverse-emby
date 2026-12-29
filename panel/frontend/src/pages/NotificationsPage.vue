<template>
  <div class="notifications-page" data-testid="notifications-page">
    <ServiceReturnLink />
    <SettingsAlerts
      :embedded="false"
      :initial-service-id="initialServiceId"
      :initial-view="initialView"
      :initial-rule-id="initialRuleId"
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
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
const initialCreateRule = computed(() => {
  const raw = normalizeQueryString(route?.query?.create).toLowerCase()
  return raw === '1' || raw === 'true'
})

function applyQueryPatch(patch, { push = false } = {}) {
  if (!router || !route) return
  const nextQuery = { ...(route.query || {}) }
  let changed = false
  for (const [key, rawVal] of Object.entries(patch || {})) {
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
  const navigate = push && typeof router.push === 'function' ? router.push : router.replace
  if (typeof navigate === 'function') {
    navigate.call(router, { query: nextQuery }).catch(() => {})
  }
}

function handleServiceFilterChange(nextServiceId) {
  applyQueryPatch({ service_id: nextServiceId }, { push: false })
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
