<template>
  <div class="notifications-page" data-testid="notifications-page">
    <ServiceReturnLink />
    <SettingsAlerts
      :embedded="false"
      :initial-service-id="initialServiceId"
      :initial-view="initialView"
      @update:service-filter="handleServiceFilterChange"
      @update:view="handleViewChange"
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

function handleServiceFilterChange(nextServiceId) {
  if (!router || typeof router.replace !== 'function' || !route) return
  const current = normalizeQueryString(route.query?.service_id)
  const next = normalizeQueryString(nextServiceId)
  if (current === next) return
  const nextQuery = { ...(route.query || {}) }
  if (next) nextQuery.service_id = next
  else delete nextQuery.service_id
  router.replace({ query: nextQuery }).catch(() => {})
}

function handleViewChange(nextView) {
  if (!router || typeof router.replace !== 'function' || !route) return
  const current = normalizeQueryString(route.query?.view)
  const next = normalizeQueryString(nextView)
  const normalizedNext = next === 'all' && !initialServiceId.value ? '' : next
  if (current === normalizedNext) return
  const nextQuery = { ...(route.query || {}) }
  if (normalizedNext) nextQuery.view = normalizedNext
  else delete nextQuery.view
  router.replace({ query: nextQuery }).catch(() => {})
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
