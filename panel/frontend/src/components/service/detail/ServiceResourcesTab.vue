<template>
  <div class="svc-resources" data-testid="service-resources-tab">
    <WorkbenchSection
      section-id="related-resources"
      data-test="diagnostics-resources-section"
      data-testid="diagnostics-resources-section"
      :model-value="isOpen"
      :title="t('serviceCenter.diagnostics.resourcesSectionTitle')"
      :summary="t('serviceCenter.diagnostics.resourcesSectionSummary')"
      :has-error="hasResourceAlert"
      :error-text="resourceAlertText"
      @update:model-value="handleToggle"
    >
      <template #icon>
        <span class="i-ph-stack" aria-hidden="true"></span>
      </template>

      <div class="svc-resources__body">
        <!-- Nodes -->
        <section class="svc-resources__group" data-testid="resources-nodes-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title">{{ t('serviceCenter.resources.nodesTitle') }}</h4>
            <RouterLink class="svc-resources__manage-link" to="/agents">
              {{ t('serviceCenter.resources.openNodesPage') }}
            </RouterLink>
          </div>
          <div class="svc-resources__list">
            <div v-for="node in nodeItems" :key="node.agent_id" class="svc-resources__row">
              <div class="svc-resources__row-main">
                <RouterLink class="svc-resources__link" :to="serviceAgentRoute(service, node.agent_id)">
                  {{ node.name }}
                </RouterLink>
                <div class="svc-resources__badges">
                  <BaseBadge v-for="role in node.roles" :key="role" tone="neutral" size="sm">
                    {{ roleLabel(role) }}
                  </BaseBadge>
                  <BaseBadge v-if="node.needsUpgrade" tone="warning" size="sm">
                    {{ t('serviceCenter.nodeState.needsUpgrade') }}
                  </BaseBadge>
                </div>
              </div>
              <StatusPill :status="node.online ? 'online' : 'offline'" :label="node.online ? t('common.online') : t('common.offline')" size="sm" />
            </div>
          </div>
        </section>

        <!-- Certificate (only for HTTPS web services) -->
        <section v-if="certInfo.applicable" class="svc-resources__group" data-testid="resources-cert-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title">{{ t('serviceCenter.resources.certificateTitle') }}</h4>
            <RouterLink class="svc-resources__manage-link" :to="serviceCertificateRoute(service, props.timeContext)">
              {{ t('serviceCenter.resources.openCertsPage') }}
            </RouterLink>
          </div>
          <div class="svc-resources__row">
            <div class="svc-resources__row-main">
              <code class="svc-resources__mono">{{ certDomain || '—' }}</code>
              <span v-if="certInfo.detail && certInfo.state === 'error'" class="svc-resources__error">
                {{ certInfo.detail }}
              </span>
            </div>
            <BaseBadge :tone="certInfo.tone" size="sm">{{ certInfo.label }}</BaseBadge>
          </div>
        </section>

        <!-- Relay Listeners -->
        <section class="svc-resources__group" data-testid="resources-relay-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title">{{ t('serviceCenter.resources.relayTitle') }}</h4>
            <RouterLink class="svc-resources__manage-link" to="/relay-listeners">
              {{ t('serviceCenter.resources.openRelayPage') }}
            </RouterLink>
          </div>
          <div v-if="listenerItems.length" class="svc-resources__list">
            <div
              v-for="item in listenerItems"
              :key="item.id"
              class="svc-resources__row"
              :data-testid="`resources-relay-${item.id}`"
            >
              <div class="svc-resources__row-main">
                <strong class="svc-resources__label">{{ item.name }}</strong>
                <span class="svc-resources__sub">{{ item.endpoint }} · {{ item.agentName }}</span>
                <div
                  v-if="item.otherServices.length"
                  class="svc-resources__refs"
                  :data-testid="`resources-relay-refs-${item.id}`"
                >
                  <span class="svc-resources__sub">{{ t('serviceCenter.resources.sharedWithServices') }}:</span>
                  <RouterLink
                    v-for="refSvc in item.otherServices"
                    :key="refSvc.id"
                    class="svc-resources__ref-link"
                    :to="`/services/${refSvc.id}`"
                  >
                    {{ refSvc.name }}
                  </RouterLink>
                </div>
              </div>
              <div class="svc-resources__badges">
                <BaseBadge v-if="item.managed" tone="primary" size="sm">
                  {{ t('serviceCenter.resources.managedByService') }}
                </BaseBadge>
                <BaseBadge v-if="!item.managed || item.shared" tone="neutral" size="sm">
                  {{ t('serviceCenter.resources.sharedListener') }}
                </BaseBadge>
              </div>
            </div>
          </div>
          <p v-else class="svc-resources__empty">{{ t('serviceCenter.resources.noRelayListeners') }}</p>
        </section>

        <!-- Egress Profile & Policy -->
        <div class="svc-resources__pair">
          <section class="svc-resources__subblock" data-testid="resources-egress-section">
            <div class="svc-resources__head">
              <h4 class="svc-resources__title">{{ t('serviceCenter.resources.egressTitle') }}</h4>
              <RouterLink class="svc-resources__manage-link" to="/egress-profiles">
                {{ t('serviceCenter.resources.openEgressPage') }}
              </RouterLink>
            </div>
            <div v-if="egressProfile" class="svc-resources__row">
              <strong class="svc-resources__label">{{ egressProfile.name }}</strong>
              <BaseBadge tone="neutral" size="sm" mono>#{{ egressProfile.id }}</BaseBadge>
            </div>
            <p v-else class="svc-resources__empty">{{ t('serviceCenter.resources.egressDirect') }}</p>
          </section>

          <section class="svc-resources__subblock" data-testid="resources-policy-section">
            <div class="svc-resources__head">
              <h4 class="svc-resources__title">{{ t('serviceCenter.resources.policyTitle') }}</h4>
              <RouterLink class="svc-resources__manage-link" to="/plugins">
                {{ t('serviceCenter.resources.openPluginsPage') }}
              </RouterLink>
            </div>
            <div v-if="policyId" class="svc-resources__row">
              <code class="svc-resources__mono">{{ policyId }}</code>
              <BaseBadge tone="primary" size="sm">{{ t('serviceCenter.resources.policyBound') }}</BaseBadge>
            </div>
            <p v-else class="svc-resources__empty">{{ t('serviceCenter.resources.noPolicy') }}</p>
          </section>
        </div>

        <!-- Observability Links (Logs, Alerts & AI/MCP) -->
        <section class="svc-resources__group" data-testid="resources-observability-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title">{{ t('serviceCenter.resources.observabilityTitle') }}</h4>
          </div>
          <div class="svc-resources__links-row">
            <BaseButton
              variant="secondary"
              size="sm"
              :to="{ path: '/logs', query: { service_id: String(service.id), ...timeContext } }"
              data-testid="resources-logs-link"
            >
              {{ t('serviceCenter.links.viewAccessLogs') }}
            </BaseButton>
            <BaseButton
              variant="secondary"
              size="sm"
              :to="{ path: '/notifications', query: { service_id: String(service.id), ...timeContext } }"
              data-testid="resources-alerts-link"
            >
              {{ t('serviceCenter.links.viewAlerts') }}
            </BaseButton>
            <BaseButton
              variant="secondary"
              size="sm"
              :to="{ path: '/settings', query: { tab: 'mcp' } }"
              data-testid="resources-mcp-link"
            >
              {{ t('serviceCenter.links.openMcp') }}
            </BaseButton>
          </div>
        </section>
      </div>
    </WorkbenchSection>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, StatusPill, WorkbenchSection } from '../../base'
import { useI18n } from '../../../i18n'
import {
  serviceAgentRoute,
  findAgentName,
  findListenerReferencingServices,
  serviceCertificateRoute,
  serviceCertificateInfo,
  serviceRelayListenerIds
} from '../list/servicePresenter.js'
import { useServiceRelayFacts } from '../serviceRelayFacts.js'

const props = defineProps({
  timeContext: { type: Object, default: () => ({}) },
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  relayListeners: { type: Array, default: () => [] },
  allServices: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  defaultOpen: { type: Boolean, default: false }
})

const { t } = useI18n()

const nodeItems = computed(() => {
  const fromNodes = Array.isArray(props.service?.nodes) ? props.service.nodes : []
  if (fromNodes.length) {
    return fromNodes.map((node) => ({
      agent_id: node.agent_id,
      name: node.name || findAgentName(node.agent_id, props.agents),
      roles: Array.isArray(node.roles) ? node.roles : [],
      online: node.online !== false,
      needsUpgrade: node.state === 'blocked' || node.blocked === 'needs_upgrade'
    }))
  }
  const fallback = []
  if (props.service?.entry_agent_id) {
    fallback.push({
      agent_id: props.service.entry_agent_id,
      name: findAgentName(props.service.entry_agent_id, props.agents),
      roles: ['entry'],
      online: true,
      needsUpgrade: false
    })
  }
  return fallback
})

const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const certDomain = computed(() => props.service?.certificate?.domain || props.service?.state?.certificate?.domain || '')

const resourceIssueCount = computed(() => {
  let count = 0
  for (const node of nodeItems.value) {
    if (!node.online || node.needsUpgrade) count += 1
  }
  if (certInfo.value.applicable && (certInfo.value.state === 'error' || certInfo.value.state === 'failed')) {
    count += 1
  }
  if (props.service?.status === 'deleting' || props.service?.deletion?.pending) {
    count += 1
  }
  return count
})

const hasResourceAlert = computed(() => resourceIssueCount.value > 0)
const resourceAlertText = computed(() => (
  resourceIssueCount.value > 0
    ? t('serviceCenter.diagnostics.syncSectionAlert', { count: resourceIssueCount.value })
    : ''
))

const userToggled = ref(false)
const isOpen = ref(Boolean(props.defaultOpen || hasResourceAlert.value))

function handleToggle(val) {
  userToggled.value = true
  isOpen.value = Boolean(val)
}

watch(
  () => props.service?.id,
  () => {
    userToggled.value = false
    isOpen.value = Boolean(props.defaultOpen || hasResourceAlert.value)
  }
)

watch(
  () => props.defaultOpen,
  (next) => {
    if (next) isOpen.value = true
  }
)

watch(hasResourceAlert, (next) => {
  if (!userToggled.value) isOpen.value = Boolean(props.defaultOpen || next)
})

// Listener names and sharing services load only while the panel is open.
const relayFacts = useServiceRelayFacts(computed(() => props.service), {
  enabled: computed(() => isOpen.value && !props.relayListeners.length)
})
const knownListeners = computed(() => (props.relayListeners.length ? props.relayListeners : relayFacts.relayListeners.value))
const knownServices = computed(() => (props.allServices.length ? props.allServices : relayFacts.referencingServices.value))

const listenerItems = computed(() => {
  const ids = serviceRelayListenerIds(props.service)
  const managedId = Number(props.service?.routing?.managed_listener_id) || 0
  return ids.map((id) => {
    const found = (knownListeners.value || []).find((item) => Number(item?.id) === id)
    const managed = (managedId > 0 && id === managedId && (found?.managed_by_service_id == null || Number(found.managed_by_service_id) === Number(props.service?.id)))
      || (found?.managed_by_service_id != null && Number(found.managed_by_service_id) === Number(props.service?.id))
    const otherServices = findListenerReferencingServices(id, {
      allServices: knownServices.value,
      listener: found,
      excludeServiceIds: [props.service?.id]
    })
    return {
      id,
      name: found?.name || t('serviceCenter.resources.listenerFallback', { id }),
      endpoint: found ? `${found.public_host || found.listen_host || '0.0.0.0'}:${found.listen_port || ''}` : `#${id}`,
      agentName: found?.agent_name || (found?.agent_id ? findAgentName(found.agent_id, props.agents) : '—'),
      managed,
      shared: otherServices.length > 0,
      otherServices
    }
  })
})

const egressProfile = computed(() => {
  const id = Number(props.service?.egress_profile_id) || 0
  if (id <= 0) return null
  const found = (props.egressProfiles || []).find((item) => Number(item?.id) === id)
  return found || { id, name: `#${id}` }
})

const policyId = computed(() => {
  const ref = props.service?.policy_ref
  if (!ref) return ''
  if (typeof ref === 'string') return ref
  return ref.policy_id || ref.id || ''
})

function roleLabel(role) {
  const key = `serviceCenter.nodeRoles.${role}`
  const translated = t(key)
  return translated === key ? role : translated
}
</script>

<style scoped>
.svc-resources {
  min-width: 0;
}

.svc-resources__body {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-resources__group {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.svc-resources__body > .svc-resources__group + .svc-resources__group,
.svc-resources__body > .svc-resources__group + .svc-resources__pair,
.svc-resources__body > .svc-resources__pair + .svc-resources__group {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-resources__pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
  min-width: 0;
}

.svc-resources__subblock {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-resources__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-resources__title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.svc-resources__manage-link {
  font-size: var(--text-xs);
  color: var(--color-primary);
  text-decoration: none;
}

.svc-resources__manage-link:hover {
  text-decoration: underline;
}

.svc-resources__list {
  display: grid;
}

.svc-resources__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-2) 0;
}

.svc-resources__list > .svc-resources__row + .svc-resources__row {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-resources__row-main {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-resources__link {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  text-decoration: none;
}

.svc-resources__link:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.svc-resources__badges,
.svc-resources__links-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-resources__refs {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  margin-top: 2px;
}

.svc-resources__ref-link {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  text-decoration: none;
}

.svc-resources__ref-link:hover {
  text-decoration: underline;
}

.svc-resources__label {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.svc-resources__sub,
.svc-resources__empty {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-resources__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-resources__error {
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

@media (max-width: 760px) {
  .svc-resources__pair {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
