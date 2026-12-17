<template>
  <div class="svc-topo" data-testid="service-topology-diagram">
    <div class="svc-topo__header">
      <h4 class="svc-topo__title">{{ t('serviceCenter.topology.title') }}</h4>
      <BaseBadge :tone="pathInfo.tone" size="sm">{{ pathInfo.label }}</BaseBadge>
    </div>

    <div class="svc-topo__flow" role="list" :aria-label="t('serviceCenter.topology.aria')">
      <!-- Client -->
      <div class="svc-topo__node svc-topo__node--client" role="listitem">
        <span class="svc-topo__role">{{ t('serviceCenter.topology.client') }}</span>
        <strong class="svc-topo__label">{{ service.kind === 'web' ? t('serviceCenter.topology.browser') : t('serviceCenter.topology.tcpUdpClient') }}</strong>
        <code class="svc-topo__sub">{{ entryAddress }}</code>
      </div>

      <span class="svc-topo__connector" aria-hidden="true">→</span>

      <!-- Entry Node (and optional retiring entry during cutover) -->
      <div class="svc-topo__group" role="listitem">
        <div
          class="svc-topo__node"
          :class="nodeCardClass(entryNode)"
          data-testid="topology-entry-node"
        >
          <span class="svc-topo__role">{{ t('serviceCenter.topology.entryNode') }}</span>
          <strong class="svc-topo__label">{{ entryNodeLabel }}</strong>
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
          <strong class="svc-topo__label">{{ cutoverOldNodeLabel }}</strong>
          <span class="svc-topo__meta">
            <BaseBadge tone="warning" size="sm">
              {{ service.cutover?.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
            </BaseBadge>
          </span>
        </div>
      </div>

      <!-- Relay / Service Side Node when distinct or relay mode -->
      <template v-if="showRelayStage">
        <span class="svc-topo__connector" aria-hidden="true">→</span>
        <div
          class="svc-topo__node"
          :class="nodeCardClass(serviceNode)"
          role="listitem"
          data-testid="topology-relay-node"
        >
          <span class="svc-topo__role">
            {{ isCustomRelay ? t('serviceCenter.topology.customRelay') : t('serviceCenter.topology.serviceNode') }}
          </span>
          <strong class="svc-topo__label">{{ relayStageLabel }}</strong>
          <span v-if="relayStageDetail" class="svc-topo__sub">{{ relayStageDetail }}</span>
          <span v-if="serviceNode" class="svc-topo__meta">
            <StatusPill :status="nodePillStatus(serviceNode)" :label="nodeStateLabel(serviceNode)" size="sm" />
          </span>
        </div>
      </template>

      <!-- Backend(s) -->
      <template v-if="!isProxyEntry">
        <span class="svc-topo__connector" aria-hidden="true">→</span>
        <div class="svc-topo__node svc-topo__node--backend" role="listitem" data-testid="topology-backend-node">
          <span class="svc-topo__role">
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
import { BaseBadge, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  serviceBackendLabels,
  serviceEntrySummary,
  servicePathInfo,
  serviceRelayListenerIds
} from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] }
})

const { t } = useI18n()

const pathInfo = computed(() => servicePathInfo(props.service, t))
const entryAddress = computed(() => serviceEntrySummary(props.service))
const backendLabels = computed(() => serviceBackendLabels(props.service, t))
const isProxyEntry = computed(() => props.service?.kind === 'port' && props.service?.entry?.listen_mode === 'proxy')

const nodesList = computed(() => (Array.isArray(props.service?.nodes) ? props.service.nodes : []))
const entryNode = computed(() => nodesList.value.find((n) => n.agent_id === props.service?.entry_agent_id) || null)
const serviceNode = computed(() => {
  const sid = props.service?.service_agent_id
  if (!sid || sid === props.service?.entry_agent_id) return null
  return nodesList.value.find((n) => n.agent_id === sid) || null
})

const entryNodeLabel = computed(() => entryNode.value?.name || findAgentName(props.service?.entry_agent_id, props.agents) || '—')

const cutoverOldNodeLabel = computed(() => {
  const fromId = props.service?.cutover?.from_agent_id
  if (!fromId || fromId === props.service?.entry_agent_id) return ''
  return findAgentName(fromId, props.agents)
})

const relayListenerIds = computed(() => serviceRelayListenerIds(props.service))
const isCustomRelay = computed(() => pathInfo.value.mode === 'custom' && !serviceNode.value)

const showRelayStage = computed(() => {
  if (serviceNode.value) return true
  if (pathInfo.value.mode === 'relay' || pathInfo.value.mode === 'custom') return true
  return relayListenerIds.value.length > 0
})

const relayStageLabel = computed(() => {
  if (serviceNode.value) return serviceNode.value.name || findAgentName(serviceNode.value.agent_id, props.agents)
  if (props.service?.service_agent_id && props.service.service_agent_id !== props.service.entry_agent_id) {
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
  if (!node) return 'unknown'
  if (node.state === 'applied') return 'active'
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return 'blocked'
  if (node.state === 'offline') return 'offline'
  if (node.state === 'failed') return 'failed'
  return 'pending'
}

function nodeStateLabel(node) {
  if (!node) return t('serviceCenter.nodeState.unknown')
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return t('serviceCenter.nodeState.needsUpgrade')
  const key = `serviceCenter.nodeState.${node.state}`
  const translated = t(key)
  return translated === key ? node.state : translated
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
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  min-width: 0;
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
  padding-bottom: 2px;
  min-width: 0;
}

.svc-topo__group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  flex: 1 1 0;
  min-width: 10.5rem;
}

.svc-topo__node {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  flex: 1 1 0;
  min-width: 10.5rem;
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-topo__node--retiring {
  border-style: dashed;
  border-color: color-mix(in srgb, var(--color-warning) 55%, var(--color-border-default));
  background: var(--color-warning-50);
}

.svc-topo__node--warning {
  border-color: color-mix(in srgb, var(--color-warning) 55%, var(--color-border-default));
}

.svc-topo__node--danger {
  border-color: color-mix(in srgb, var(--color-danger) 55%, var(--color-border-default));
}

.svc-topo__role {
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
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

.svc-topo__sub {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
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
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  font-size: var(--text-base);
  flex-shrink: 0;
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
    min-width: 0;
    width: 100%;
  }

  .svc-topo__connector {
    transform: rotate(90deg);
    padding: 2px 0;
  }
}
</style>
