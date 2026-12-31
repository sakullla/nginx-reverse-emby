<template>
  <BaseButton
    v-if="id"
    variant="ghost"
    size="sm"
    class="service-return"
    data-testid="service-return"
    :to="destination"
    @click.capture="returnToService"
  >
    <span class="i-ph-arrow-left" aria-hidden="true"></span>
    {{ t('routes.serviceDetail') }} #{{ id }}
  </BaseButton>
</template>

<script setup>
import { serviceTimeContext } from '../service/detail/serviceContext.js'
import { logNodeId } from '../logs/logScope.js'
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

// Only a caller that has resolved the linked node and service can supply it.
const props = defineProps({ agentId: { type: String, default: '' } })
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const id = computed(() => {
  const value = route?.query?.service_id
  return typeof value === 'string' && /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? value : ''
})
const destination = computed(() => {
  const query = serviceTimeContext(route.query)
  const agentId = logNodeId(props.agentId)
  if (!query.alert_scope && agentId && agentId === route.query.agent_id) query.agent_id = agentId
  else if (query.since && route.query.agent_id !== undefined) query.alert_scope = 'service'
  return { name: 'service-detail', params: { id: id.value }, ...(query.since || query.agent_id ? { query } : {}) }
})

// Reuse the original detail entry so its previous list entry retains the
// exact filters and the panel's scroll position. Deep links use destination.
function returnToService(event) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return
  const previous = window.history.state?.back
  if (typeof previous !== 'string' || previous.split(/[?#]/, 1)[0] !== `/services/${id.value}`) return
  const current = destination.value.query
  if (current?.since || current?.agent_id) {
    const params = new URL(previous, window.location.href).searchParams
    const previousTime = serviceTimeContext(Object.fromEntries(params))
    if (current.since !== previousTime.since || current.until !== previousTime.until ||
        current.alert_at !== previousTime.alert_at || current.alert_scope !== previousTime.alert_scope ||
        (current.alert_scope && params.has('agent_id')) ||
        (current.agent_id && current.agent_id !== params.get('agent_id'))) return
  }
  event.preventDefault()
  router.back()
}
</script>

<style scoped>
.service-return {
  justify-self: start;
  align-self: flex-start;
}
</style>
