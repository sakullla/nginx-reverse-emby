<template>
  <div
    class="svc-topo"
    :class="{ 'svc-topo--embedded': embedded }"
    data-testid="service-topology-diagram"
  >
    <div v-if="!embedded" class="svc-topo__header">
      <h4 class="svc-topo__title">{{ t('serviceCenter.topology.title') }}</h4>
      <span class="svc-topo__path-label">{{ pathInfo.label }}</span>
    </div>

    <div class="svc-topo__flow" role="list" :aria-label="t('serviceCenter.topology.aria')">
      <!-- Client / Entry address -->
      <div v-if="!embedded" class="svc-topo__node svc-topo__node--client" role="listitem" data-testid="topology-client-node">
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

      <div v-if="!embedded" class="svc-topo__connector" aria-hidden="true">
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
            <span v-if="embedded && entryProtocolTag" class="svc-topo__connector-tag">· {{ entryProtocolTag }}</span>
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
            <span class="svc-topo__retiring-state">
              {{ service.cutover?.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
            </span>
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
              v-for="(item, idx) in showAll ? backendLabels : backendLabels.slice(0, 3)"
              :key="`${item}-${idx}`"
              class="svc-topo__sub"
            >
              {{ item }}
            </code>
            <button
              v-if="backendLabels.length > 3"
              type="button"
              class="svc-topo__more"
              :aria-expanded="showAll"
              @click="showAll = !showAll"
            >
              {{ showAll ? t('serviceCenter.topology.fewerBackends') : t('serviceCenter.topology.moreBackends', { count: backendLabels.length - 3 }) }}
              <span :class="showAll ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            </button>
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
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { CopyField, StatusPill } from '../../base'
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
import { nodePillStatus as pillStatus, nodeStateLabel as stateLabel, nodeSyncState } from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  embedded: { type: Boolean, default: false },
  interactiveEntry: { type: Boolean, default: true }
})

const { t } = useI18n()
const showAll = ref(false)
watch(() => props.service.id, () => { showAll.value = false })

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
  const state = nodeSyncState(node)
  if (['failed', 'offline', 'missing'].includes(state)) return 'svc-topo__node--danger'
  if (state === 'blocked') return 'svc-topo__node--warning'
  return ''
}
</script>

<style scoped>
.svc-topo {
  display: grid;
  gap: var(--space-3);
  grid-template-columns: minmax(0, 1fr);
  container: topology / inline-size;
  min-width: 0;
}

.svc-topo:not(.svc-topo--embedded) {
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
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

.svc-topo__path-label {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.svc-topo__flow {
  display: flex;
  align-items: start;
  gap: var(--space-2);
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.svc-topo--embedded .svc-topo__flow {
  padding: 0;
  background: transparent;
}

.svc-topo__group,
.svc-topo__node {
  flex: 1 1 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-topo__node--client,
.svc-topo__node--backend { flex-grow: 1.36; }

.svc-topo__node--retiring {
  gap: var(--space-1);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-topo__role {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 1.5rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-topo__stage-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  color: var(--color-text-tertiary);
}

.svc-topo__node--danger .svc-topo__stage-icon { color: var(--color-danger); }
.svc-topo__node--warning .svc-topo__stage-icon,
.svc-topo__retiring-state { color: var(--color-warning); }
.svc-topo__retiring-state { font-size: var(--text-xs); }

.svc-topo__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-topo__node-link {
  justify-self: start;
  max-width: 100%;
  text-decoration: none;
}

.svc-topo__node-link:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-topo__entry-row {
  display: flex;
  align-items: center;
  margin-block: calc(-1 * var(--space-1));
  min-width: 0;
}

.svc-topo__entry-row :deep(.copy-field__value) {
  white-space: normal;
  color: var(--color-text-secondary);
}

.svc-topo__open-link {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-sm);
  color: var(--color-primary);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.svc-topo__open-link:hover { background: var(--color-bg-hover); }

.svc-topo__sub {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.svc-topo__backends {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
}

.svc-topo__more {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: var(--space-1);
  border: 0;
  padding: var(--space-1) 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-topo__connector {
  flex: 0 0 auto;
  display: grid;
  place-items: center;
  min-width: 1.75rem;
  color: var(--color-text-tertiary);
}

.svc-topo__connector-tag {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-topo__connector-arrow {
  width: 1.25rem;
  height: 1.25rem;
}

.svc-topo__connector-arrow:only-child { margin-top: var(--space-1); }

.svc-topo__note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

/* Use the space in the card, including on tablets with a visible sidebar. */
@container topology (max-width: 45rem) {
  .svc-topo__flow {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1-5);
    padding: var(--space-3-5);
  }

  .svc-topo__node {
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 2px var(--space-2);
  }

  .svc-topo__entry-row,
  .svc-topo__backends,
  .svc-topo__role,
  .svc-topo__sub { grid-column: 1 / -1; }

  .svc-topo__role { min-height: 1.375rem; }
  .svc-topo__meta { grid-column: 2; grid-row: 2; }

  .svc-topo__connector {
    display: flex;
    flex-direction: row-reverse;
    justify-content: start;
    gap: var(--space-2);
  }

  .svc-topo__connector-arrow { transform: rotate(90deg); }
  .svc-topo__connector-arrow:only-child { margin: 0; }
  .svc-topo:not(.svc-topo--embedded) .svc-topo__connector::before {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--color-border-default);
  }

  .svc-topo__node--retiring { margin-top: var(--space-1); }
  .svc-topo--embedded .svc-topo__flow { gap: var(--space-1); }
  .svc-topo--embedded .svc-topo__connector { color: var(--color-text-muted); }
  .svc-topo--embedded .svc-topo__connector-arrow { width: 1rem; height: 1rem; }
  .svc-topo--embedded .svc-topo__group { gap: 0; }
  .svc-topo__node-link { padding-block: var(--space-1); }
  .svc-topo__more { min-height: 2.25rem; }
}

@container topology (max-width: 15rem) {
  .svc-topo__node { grid-template-columns: minmax(0, 1fr); }
  .svc-topo__meta { grid-column: 1; grid-row: auto; }
}
</style>
