<template>
  <div class="svc-resources" data-testid="service-resources-tab">
    <WorkbenchSection
      flat
      section-id="related-resources"
      data-test="diagnostics-resources-section"
      data-testid="diagnostics-resources-section"
      :model-value="isOpen"
      :title="t('serviceCenter.diagnostics.resourcesSectionTitle')"
      :has-error="hasResourceAlert"
      :error-text="resourceAlertText"
      @update:model-value="handleToggle"
    >
      <div class="svc-resources__body">
        <!-- Nodes -->
        <section class="svc-resources__group" data-testid="resources-nodes-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title"><span class="i-ph-hard-drives" aria-hidden="true"></span>{{ t('serviceCenter.resources.nodesTitle') }}</h4>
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
                  <span v-if="node.roles.length">{{ node.roles.map(roleLabel).join(' · ') }}</span>
                  <span v-if="node.needsUpgrade" data-tone="warning"><StatusMark tone="warning" /> {{ t('serviceCenter.nodeState.needsUpgrade') }}</span>
                </div>
              </div>
              <StatusPill v-if="node.online !== null" :status="node.online ? 'online' : 'offline'" :label="node.online ? t('common.online') : t('common.offline')" size="sm" />
            </div>
          </div>
        </section>

        <!-- Certificate (only for HTTPS web services) -->
        <section v-if="certInfo.applicable" class="svc-resources__group" data-testid="resources-cert-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title"><span class="i-ph-certificate" aria-hidden="true"></span>{{ t('serviceCenter.resources.certificateTitle') }}</h4>
            <RouterLink class="svc-resources__manage-link" :to="serviceCertificateRoute(service, props.timeContext)">
              {{ t('serviceCenter.resources.openCertsPage') }}
            </RouterLink>
          </div>
          <div class="svc-resources__row">
            <div class="svc-resources__row-main">
              <code class="svc-resources__mono">{{ certDomain || '—' }}</code>
              <span v-if="certInfo.detail && certInfo.state === 'error'" class="svc-resources__error">
                {{ safeChangeText(certInfo.detail) }}
              </span>
            </div>
            <span class="svc-resources__status" :data-tone="certInfo.tone"><StatusMark :tone="certInfo.tone === 'primary' ? 'info' : certInfo.tone" /> {{ certInfo.label }}</span>
          </div>
        </section>

        <!-- Relay Listeners -->
        <section class="svc-resources__group" data-testid="resources-relay-section">
          <div class="svc-resources__head">
            <h4 class="svc-resources__title"><span class="i-ph-git-branch" aria-hidden="true"></span>{{ t('serviceCenter.resources.relayTitle') }}</h4>
            <RouterLink class="svc-resources__manage-link" to="/relay-listeners">
              {{ t('serviceCenter.resources.openRelayPage') }}
            </RouterLink>
          </div>
          <div v-if="lookupNotice" class="svc-resources__notice" role="status" data-testid="resources-relay-notice">
            {{ lookupNotice }}
            <BaseButton
              v-if="relayFacts.failed.value"
              variant="secondary"
              size="sm"
              :loading="relayFacts.loading.value"
              data-testid="resources-relay-retry"
              @click="relayFacts.retryFailed"
            >{{ t('common.retry') }}</BaseButton>
          </div>
          <div v-if="listenerItems.length" class="svc-resources__list">
            <div
              v-for="item in listenerItems"
              :key="item.id"
              class="svc-resources__row"
              :data-testid="`resources-relay-${item.id}`"
            >
              <div class="svc-resources__row-main">
                <RouterLink class="svc-resources__link" :to="resourceRoute('/relay-listeners', item.id)">
                  {{ item.name }}
                </RouterLink>
                <div class="svc-resources__endpoint">
                  <code v-if="item.endpoint" class="svc-resources__mono">{{ item.endpoint }}</code>
                  <CopyButton
                    v-if="item.endpoint"
                    :value="item.endpoint"
                    :label="t('serviceCenter.resources.copyEndpoint')"
                  />
                  <span class="svc-resources__sub">{{ item.agentName }}</span>
                </div>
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
                <span v-if="item.managed">
                  {{ t('serviceCenter.resources.managedByService') }}
                </span>
                <span v-if="!item.managed || item.shared">
                  {{ t('serviceCenter.resources.sharedListener') }}
                </span>
              </div>
            </div>
          </div>
          <p v-else class="svc-resources__empty">{{ t(service.path?.mode === 'direct' ? 'serviceCenter.resources.noRelayListeners' : 'serviceCenter.resources.noLinkedListeners') }}</p>
        </section>

        <!-- Egress Profile & Policy -->
        <div class="svc-resources__pair">
          <section class="svc-resources__subblock" data-testid="resources-egress-section">
            <div class="svc-resources__head">
              <h4 class="svc-resources__title"><span class="i-ph-arrow-square-out" aria-hidden="true"></span>{{ t('serviceCenter.resources.egressTitle') }}</h4>
              <RouterLink class="svc-resources__manage-link" to="/egress-profiles">
                {{ t('serviceCenter.resources.openEgressPage') }}
              </RouterLink>
            </div>
            <div v-if="egressProfile" class="svc-resources__row">
              <RouterLink class="svc-resources__link" :to="resourceRoute('/egress-profiles', egressProfile.id)">
                {{ egressProfile.name }}
              </RouterLink>
              <span v-if="egressProfile.name !== '#' + egressProfile.id" class="svc-resources__sub">#{{ egressProfile.id }}</span>
            </div>
            <p v-else class="svc-resources__empty">{{ t('serviceCenter.resources.egressDirect') }}</p>
          </section>

          <section class="svc-resources__subblock" data-testid="resources-policy-section">
            <div class="svc-resources__head">
              <h4 class="svc-resources__title"><span class="i-ph-shield-check" aria-hidden="true"></span>{{ t('serviceCenter.resources.policyTitle') }}</h4>
              <RouterLink class="svc-resources__manage-link" to="/plugins">
                {{ t('serviceCenter.resources.openPluginsPage') }}
              </RouterLink>
            </div>
            <div v-if="policyId" class="svc-resources__row">
              <code class="svc-resources__mono">{{ policyId }}</code>
            </div>
            <p v-else class="svc-resources__empty">{{ t('serviceCenter.resources.noPolicy') }}</p>
          </section>
        </div>
      </div>
    </WorkbenchSection>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseButton, StatusMark, StatusPill, WorkbenchSection } from '../../base'
import CopyButton from '../../common/CopyButton.vue'
import { listenerEndpoint } from '../../relay/endpointState.mjs'
import { safeChangeText } from '../../../utils/safeChangeText.js'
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

function resourceRoute(path, id) {
  return { path, query: { ...props.timeContext, service_id: String(props.service.id), search: '#id=' + id } }
}

const nodeItems = computed(() => {
  const fromNodes = Array.isArray(props.service?.nodes) ? props.service.nodes : []
  if (fromNodes.length) {
    return fromNodes.map((node) => ({
      agent_id: node.agent_id,
      name: node.name || findAgentName(node.agent_id, props.agents),
      roles: Array.isArray(node.roles) ? node.roles : [],
      online: ['offline', 'missing'].includes(node.state) ? false : node.online ?? null,
      needsUpgrade: node.state === 'blocked' || node.blocked === 'needs_upgrade'
    }))
  }
  const fallback = []
  if (props.service?.entry_agent_id) {
    fallback.push({
      agent_id: props.service.entry_agent_id,
      name: findAgentName(props.service.entry_agent_id, props.agents),
      roles: ['entry'],
      online: null,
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
    if (node.online === false || node.needsUpgrade) count += 1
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

const lookupNotice = computed(() => {
  if (props.relayListeners.length || !relayFacts.listenerIds.value.length) return ''
  if (relayFacts.loading.value) return t('common.loading')
  if (relayFacts.failed.value) return t('serviceCenter.resources.relayFailed')
  if (!relayFacts.sharingComplete.value) return t('serviceCenter.resources.partialSharing')
  return ''
})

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
      endpoint: found ? listenerEndpoint(found) : '',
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
  container: resources / inline-size;
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-resources__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.svc-resources__group {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.svc-resources__body > .svc-resources__group + .svc-resources__group,
.svc-resources__body > .svc-resources__group + .svc-resources__pair {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-resources__pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
  gap: var(--space-4);
  min-width: 0;
}

.svc-resources__subblock {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.svc-resources__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-resources__title {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-resources__title > span { color: var(--color-primary); font-size: var(--text-sm); }
.svc-resources__manage-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.875rem;
  font-size: var(--text-xs);
  color: var(--color-primary);
  text-decoration: none;
}

.svc-resources__manage-link:hover {
  text-decoration: underline;
}

.svc-resources__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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

.svc-resources :deep(:is(.workbench-section--flat, .workbench-section--flat .workbench-section__body)) {
  background: transparent;
  box-shadow: none;
}

.svc-resources__row-main {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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

.svc-resources__status,
.svc-resources__badges {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.svc-resources [data-tone="success"] { color: var(--color-success-text); }
.svc-resources [data-tone="danger"] { color: var(--color-danger-text); }
.svc-resources [data-tone="warning"] { color: var(--color-warning-text); }

.svc-resources__badges {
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
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-resources__error {
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

.svc-resources__endpoint,
.svc-resources__notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-xs);
}

.svc-resources__notice {
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
}

@container resources (width >= 48rem) {
  .svc-resources__body {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-4) var(--space-5);
  }
  .svc-resources__body > .svc-resources__group,
  .svc-resources__pair {
    align-content: start;
    align-items: start;
  }
  .svc-resources__body > .svc-resources__group:nth-child(2) {
    border-top: 0;
    padding-top: 0;
  }
  .svc-resources__body:has(> .svc-resources__group:nth-child(3)) .svc-resources__pair {
    grid-template-columns: minmax(0, 1fr);
  }
  .svc-resources__pair:nth-child(3) { grid-column: 1 / -1; }
}

@container resources (width < 40rem) {
  .svc-resources__pair {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
