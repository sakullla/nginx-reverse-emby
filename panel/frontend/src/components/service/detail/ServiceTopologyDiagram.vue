<template>
  <div
    class="svc-topo"
    :class="{ 'svc-topo--embedded': embedded }"
    data-testid="service-topology-diagram"
  >
    <div v-if="!embedded" class="svc-topo__header">
      <h4 class="svc-topo__title">{{ t('serviceCenter.topology.title') }}</h4>
      <BaseBadge :tone="pathInfo.tone" size="sm">{{ pathInfo.label }}</BaseBadge>
    </div>

    <div class="svc-topo__flow" role="list" :aria-label="t('serviceCenter.topology.aria')">
      <!-- Client / Entry address -->
      <div class="svc-topo__node svc-topo__node--client" role="listitem" data-testid="topology-client-node">
        <span class="svc-topo__role">
          <span class="svc-topo__stage-icon" :class="service.kind === 'web' ? 'i-ph-browsers' : 'i-ph-terminal-window'" aria-hidden="true"></span>
          {{ t('serviceCenter.topology.client') }}
        </span>
        <strong class="svc-topo__label">{{ service.kind === 'web' ? t('serviceCenter.topology.browser') : t('serviceCenter.topology.tcpUdpClient') }}</strong>
        <div v-if="interactiveEntry && access.copy" class="svc-topo__entry-row">
          <CopyField
            :value="access.copy"
            :label="t('serviceCenter.fields.entryAddress')"
            inline
            mono
            data-testid="topology-entry-copy"
          />
          <a
            v-if="openHref"
            class="svc-topo__open-link"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('serviceCenter.actions.openEntry')"
            :title="t('serviceCenter.actions.openEntry')"
            data-testid="topology-open-entry"
          >
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
        <code v-else class="svc-topo__sub">{{ access.display || '—' }}</code>
      </div>

      <div class="svc-topo__connector" aria-hidden="true">
        <span v-if="entryProtocolTag" class="svc-topo__connector-tag">{{ entryProtocolTag }}</span>
        <span class="svc-topo__connector-arrow i-ph-arrow-right"></span>
      </div>

      <!-- Entry Node (and optional retiring entry during cutover) -->
      <div class="svc-topo__group" role="listitem">
        <div
          class="svc-topo__node"
          :class="nodeCardClass(entryNode)"
          data-testid="topology-entry-node"
        >
          <span class="svc-topo__role">
            <span class="svc-topo__stage-icon i-ph-hard-drives" aria-hidden="true"></span>
            {{ t('serviceCenter.topology.entryNode') }}
          </span>
          <RouterLink
            v-if="entryAgentId"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, entryAgentId)"
          >
            {{ entryNodeLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ entryNodeLabel }}</strong>
          <span class="svc-topo__meta">
            <StatusPill :status="nodePillStatus(entryNode)" :label="nodeStateLabel(entryNode)" size="sm" />
          </span>
        </div>

        <div
          v-if="cutoverOldNodeLabel"
          class="svc-topo__node svc-topo__node--retiring"
          data-testid="topology-retiring-node"
        >
          <span class="svc-topo__role">{{ t('serviceCenter.topology.retiringEntry') }}</span>
          <RouterLink
            v-if="cutoverOldAgentId"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, cutoverOldAgentId)"
          >
            {{ cutoverOldNodeLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ cutoverOldNodeLabel }}</strong>
          <span class="svc-topo__meta">
            <BaseBadge tone="warning" size="sm">
              {{ service.cutover?.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
            </BaseBadge>
          </span>
        </div>
      </div>

      <!-- Relay / Service Side Node when distinct or relay mode -->
      <template v-if="showRelayStage">
        <div class="svc-topo__connector" aria-hidden="true">
          <span class="svc-topo__connector-tag" data-testid="topology-relay-transport">{{ relayConnectorTag }}</span>
          <span class="svc-topo__connector-arrow i-ph-arrow-right"></span>
        </div>
        <div
          class="svc-topo__node"
          :class="nodeCardClass(serviceNode)"
          role="listitem"
          data-testid="topology-relay-node"
        >
          <span class="svc-topo__role">
            <span class="svc-topo__stage-icon i-ph-git-branch" aria-hidden="true"></span>
            {{ isCustomRelay ? t('serviceCenter.topology.customRelay') : t('serviceCenter.topology.serviceNode') }}
          </span>
          <RouterLink
            v-if="serviceNode?.agent_id"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, serviceNode.agent_id)"
          >
            {{ relayStageLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ relayStageLabel }}</strong>
          <span v-if="relayStageDetail" class="svc-topo__sub">{{ relayStageDetail }}</span>
          <span v-if="serviceNode" class="svc-topo__meta">
            <StatusPill :status="nodePillStatus(serviceNode)" :label="nodeStateLabel(serviceNode)" size="sm" />
          </span>
        </div>
      </template>

      <!-- Backend(s) -->
      <template v-if="!isProxyEntry">
        <div class="svc-topo__connector" aria-hidden="true">
          <span class="svc-topo__connector-arrow i-ph-arrow-right"></span>
        </div>
        <div class="svc-topo__node svc-topo__node--backend" role="listitem" data-testid="topology-backend-node">
          <span class="svc-topo__role">
            <span class="svc-topo__stage-icon i-ph-cube" aria-hidden="true"></span>
            {{ t('serviceCenter.topology.backend') }}
            <span v-if="backendLabels.length > 1" class="svc-topo__lb">
              · {{ lbStrategyLabel }}
            </span>
          </span>
          <div class="svc-topo__backends">
            <code
              v-for="(item, idx) in backendLabels.slice(0, 3)"
              :key="`${item}-${idx}`"
              class="svc-topo__sub"
            >
              {{ item }}
            </code>
            <span v-if="backendLabels.length > 3" class="svc-topo__more">
              {{ t('serviceCenter.topology.moreBackends', { count: backendLabels.length - 3 }) }}
            </span>
            <span v-if="!backendLabels.length" class="svc-topo__sub">—</span>
          </div>
        </div>
      </template>
    </div>

    <p v-if="!pathInfo.determined && pathInfo.reason" class="svc-topo__note" data-testid="topology-undetermined-note">
      {{ pathInfo.reason }}
    </p>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, CopyField, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import { formatServiceProtocol } from '../../../api/serviceModel'
import {
  findAgentName,
  safeHttpHref,
  serviceBackendLabels,
  serviceAgentRoute,
  serviceClientAddress,
  servicePathInfo,
  serviceRelayListenerIds,
  serviceTransportInfo
} from '../list/servicePresenter.js'
import { nodePillStatus as pillStatus, nodeStateLabel as stateLabel } from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  embedded: { type: Boolean, default: false },
  interactiveEntry: { type: Boolean, default: true }
})

const { t } = useI18n()

const pathInfo = computed(() => servicePathInfo(props.service, t))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))
const relayConnectorTag = computed(() => {
  const tm = String(transportInfo.value.mode || '').toLowerCase()
  const base = tm === 'quic' ? 'QUIC' : (tm === 'tls_tcp' ? 'TLS-TCP' : 'Relay')
  return transportInfo.value.accelerated ? `${base} · 2x` : base
})
const access = computed(() => serviceClientAddress(props.service, props.agents, t))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const entryProtocolTag = computed(() => {
  if (props.service?.kind === 'web') {
    const url = String(props.service?.entry?.frontend_url || '').toLowerCase()
    if (url.startsWith('https://')) return 'HTTPS'
    if (url.startsWith('http://')) return 'HTTP'
    return ''
  }
  if (props.service?.entry?.listen_mode === 'tls_sni') return 'TLS SNI'
  return formatServiceProtocol(props.service?.entry?.protocol)
})
const backendLabels = computed(() => serviceBackendLabels(props.service, t))
const isProxyEntry = computed(() => props.service?.kind === 'port' && props.service?.entry?.listen_mode === 'proxy')

const nodesList = computed(() => (Array.isArray(props.service?.nodes) ? props.service.nodes : []))
const entryAgentId = computed(() => String(props.service?.entry_agent_id || '').trim())
const entryNode = computed(() => nodesList.value.find((n) => n.agent_id === entryAgentId.value) || null)
const serviceNode = computed(() => {
  const sid = props.service?.service_agent_id
  if (!sid || sid === entryAgentId.value) return null
  return nodesList.value.find((n) => n.agent_id === sid) || null
})

const entryNodeLabel = computed(() => entryNode.value?.name || findAgentName(entryAgentId.value, props.agents) || '—')

const cutoverOldAgentId = computed(() => {
  const fromId = String(props.service?.cutover?.from_agent_id || '').trim()
  if (!fromId || fromId === entryAgentId.value) return ''
  return fromId
})

const cutoverOldNodeLabel = computed(() => (
  cutoverOldAgentId.value ? findAgentName(cutoverOldAgentId.value, props.agents) : ''
))

const relayListenerIds = computed(() => serviceRelayListenerIds(props.service))
const isCustomRelay = computed(() => pathInfo.value.mode === 'custom' && !serviceNode.value)

const showRelayStage = computed(() => {
  if (serviceNode.value) return true
  if (pathInfo.value.mode === 'relay' || pathInfo.value.mode === 'custom') return true
  return relayListenerIds.value.length > 0
})

const relayStageLabel = computed(() => {
  if (serviceNode.value) return serviceNode.value.name || findAgentName(serviceNode.value.agent_id, props.agents)
  if (props.service?.service_agent_id && props.service.service_agent_id !== entryAgentId.value) {
    return findAgentName(props.service.service_agent_id, props.agents)
  }
  const layers = Array.isArray(props.service?.routing?.relay_layers) ? props.service.routing.relay_layers : []
  if (layers.length > 1) return t('serviceCenter.topology.multiHopRelay', { count: layers.length })
  return t('serviceCenter.topology.relayHop')
})

const relayStageDetail = computed(() => {
  const managedId = Number(props.service?.routing?.managed_listener_id) || 0
  if (managedId > 0) return t('serviceCenter.topology.managedListener', { id: managedId })
  if (relayListenerIds.value.length) {
    return t('serviceCenter.topology.listenerIds', { ids: relayListenerIds.value.map((id) => `#${id}`).join(', ') })
  }
  return ''
})

const lbStrategyLabel = computed(() => {
  const strategy = String(props.service?.load_balancing?.strategy || 'adaptive').toLowerCase()
  const key = `serviceCenter.lb.${strategy}`
  const translated = t(key)
  return translated === key ? strategy : translated
})

function nodePillStatus(node) {
  return node ? pillStatus(node) : 'unknown'
}

function nodeStateLabel(node) {
  return node ? stateLabel(node, t) : t('serviceCenter.nodeState.unknown')
}

function nodeCardClass(node) {
  if (!node) return ''
  if (node.state === 'failed' || node.state === 'offline') return 'svc-topo__node--danger'
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return 'svc-topo__node--warning'
  return ''
}
</script>

<style scoped>
.svc-topo {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  min-width: 0;
  box-shadow: var(--shadow-surface);
}

.svc-topo--embedded {
  padding: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

.svc-topo__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-topo__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-topo__flow {
  display: flex;
  align-items: stretch;
  gap: var(--space-2);
  overflow-x: auto;
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-topo__group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  flex: 1 1 10.5rem;
  min-width: 10rem;
}

.svc-topo__node {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  flex: 1 1 10.5rem;
  min-width: 10rem;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.svc-topo__node--client,
.svc-topo__node--backend {
  flex: 1.3 1 13rem;
  min-width: 11.5rem;
}

.svc-topo__node--client {
  border-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-border-default));
  box-shadow: inset 0 2px 0 var(--color-primary), var(--shadow-xs);
}

.svc-topo__node--backend {
  box-shadow: inset 0 2px 0 var(--color-border-strong), var(--shadow-xs);
}

.svc-topo__node--retiring {
  border-style: dashed;
  border-color: color-mix(in srgb, var(--color-warning) 55%, var(--color-border-default));
  background: var(--color-warning-50);
}

.svc-topo__node--warning {
  border-color: var(--color-warning-border);
  box-shadow: inset 0 2px 0 var(--color-warning-solid), var(--shadow-xs);
}

.svc-topo__node--danger {
  border-color: var(--color-danger-border);
  box-shadow: inset 0 2px 0 var(--color-danger-solid), var(--shadow-xs);
}

.svc-topo__role {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.svc-topo__stage-icon {
  flex-shrink: 0;
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-muted);
}

.svc-topo__node--client .svc-topo__stage-icon {
  color: var(--color-primary);
}

.svc-topo__lb {
  text-transform: none;
  letter-spacing: 0;
}

.svc-topo__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.svc-topo__node-link {
  text-decoration: none;
}

.svc-topo__node-link:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.svc-topo__entry-row {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  max-width: 100%;
}

.svc-topo__entry-row :deep(.copy-field) {
  min-width: 0;
  max-width: 100%;
}

.svc-topo__open-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.5rem;
  height: 1.5rem;
  border-radius: var(--radius-sm);
  color: var(--color-primary);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.svc-topo__open-link:hover {
  background: var(--color-bg-hover);
}

.svc-topo__open-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-topo__sub {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.svc-topo__backends {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.svc-topo__more {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.svc-topo__meta {
  margin-top: auto;
  padding-top: var(--space-1);
}

.svc-topo__connector {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  align-self: center;
  gap: 3px;
  min-width: 2rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.svc-topo__connector-tag {
  padding: 1px var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
  white-space: nowrap;
}

.svc-topo__connector-arrow {
  width: 1rem;
  height: 1rem;
}

.svc-topo__note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 768px) {
  .svc-topo__flow {
    flex-direction: column;
    overflow-x: visible;
  }

  .svc-topo__node,
  .svc-topo__group {
    box-sizing: border-box;
    min-width: 0;
    width: 100%;
  }

  .svc-topo__connector {
    flex-direction: row;
    gap: var(--space-1-5);
    padding: 2px 0;
  }

  .svc-topo__connector-arrow {
    transform: rotate(90deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .svc-topo__open-link {
    transition: none;
  }
}
</style>
