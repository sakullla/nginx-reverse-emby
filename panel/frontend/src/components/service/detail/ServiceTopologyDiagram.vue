<template>
  <div class="svc-topo" data-testid="service-topology-diagram">
    <div class="svc-topo__flow" role="list" :aria-label="t('serviceCenter.topology.aria')">
      <!-- Entry node, plus the entry being replaced during a cutover -->
      <div class="svc-topo__group" role="listitem">
        <div class="svc-topo__node" data-testid="topology-entry-node">
          <span class="svc-topo__role">{{ t('serviceCenter.topology.entryNode') }}</span>
          <RouterLink
            v-if="entryAgentId"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, entryAgentId)"
          >
            {{ entryNodeLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ entryNodeLabel }}</strong>
          <StatusPill v-if="needsNotice(entryNode)" :status="nodePillStatus(entryNode)" :label="nodeStateLabel(entryNode, t)" size="sm" />
        </div>

        <div v-if="cutoverOldNodeLabel" class="svc-topo__node svc-topo__node--retiring" data-testid="topology-retiring-node">
          <span class="svc-topo__role">{{ t('serviceCenter.topology.retiringEntry') }}</span>
          <RouterLink class="svc-topo__label svc-topo__node-link" :to="serviceAgentRoute(service, cutoverOldAgentId)">
            {{ cutoverOldNodeLabel }}
          </RouterLink>
          <span class="svc-topo__retiring-state">
            {{ service.cutover?.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
          </span>
        </div>
      </div>

      <!-- The transport is stated once: on the link it applies to. -->
      <div class="svc-topo__connector" role="listitem">
        <span class="svc-topo__connector-tag">
          <span :data-testid="transportInfo.label ? 'overview-transport-badge' : 'overview-path-badge'">{{ transportLabel }}</span>
          <span
            v-if="transportInfo.rttMs"
            :title="t('serviceCenter.overview.rttLabel')"
            :data-tone="transportInfo.rttMs >= 150 ? 'warning' : undefined"
            data-testid="overview-rtt-badge"
          >{{ transportInfo.rttMs }} ms</span>
        </span>
        <span class="svc-topo__line" aria-hidden="true"></span>
      </div>

      <!-- Service-side node or custom Relay chain -->
      <template v-if="showRelayStage">
        <div class="svc-topo__node" role="listitem" data-testid="topology-relay-node">
          <span class="svc-topo__role">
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
          <StatusPill v-if="needsNotice(serviceNode)" :status="nodePillStatus(serviceNode)" :label="nodeStateLabel(serviceNode, t)" size="sm" />
        </div>
        <div class="svc-topo__connector svc-topo__connector--plain" aria-hidden="true">
          <span class="svc-topo__line"></span>
        </div>
      </template>

      <div class="svc-topo__node svc-topo__node--backend" role="listitem" data-testid="topology-backend-node">
        <span class="svc-topo__role">{{ t('serviceCenter.topology.backend') }}</span>
        <code
          v-for="(item, idx) in showAll ? backendLabels : backendLabels.slice(0, 3)"
          :key="`${item}-${idx}`"
          class="svc-topo__backend"
        >{{ item }}</code>
        <button
          v-if="backendLabels.length > 3"
          type="button"
          class="svc-topo__more"
          :aria-expanded="showAll"
          @click="showAll = !showAll"
        >
          {{ showAll ? t('serviceCenter.topology.fewerBackends') : t('serviceCenter.topology.moreBackends', { count: backendLabels.length - 3 }) }}
        </button>
        <span v-if="!backendLabels.length">{{ t(isProxyEntry ? 'serviceCenter.common.proxyEntryNoBackend' : 'serviceCenter.common.noBackend') }}</span>
      </div>
    </div>

    <p v-if="!pathInfo.determined && pathInfo.reason" class="svc-topo__note" data-testid="topology-undetermined-note">
      {{ pathInfo.reason }}
    </p>
  </div>
</template>

<script setup>
// Forwarding path of the service. Healthy nodes show their name only; a node
// state appears when it is something other than applied. Listener ids and the
// balancing strategy are listed in the details of the overview.
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  serviceBackendLabels,
  serviceAgentRoute,
  servicePathInfo,
  serviceRelayListenerIds,
  serviceTransportInfo
} from '../list/servicePresenter.js'
import { nodePillStatus, nodeStateLabel, nodeSyncState } from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] }
})

const { t } = useI18n()
const showAll = ref(false)
watch(() => props.service.id, () => { showAll.value = false })

const pathInfo = computed(() => servicePathInfo(props.service, t))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))
const transportLabel = computed(() => (
  transportInfo.value.mode === 'direct' ? t('serviceCenter.path.direct') : transportInfo.value.label || pathInfo.value.label
))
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
  return fromId === entryAgentId.value ? '' : fromId
})
const cutoverOldNodeLabel = computed(() => findAgentName(cutoverOldAgentId.value, props.agents))

const isCustomRelay = computed(() => pathInfo.value.mode === 'custom' && !serviceNode.value)

const showRelayStage = computed(() => (
  Boolean(serviceNode.value)
  || ['relay', 'custom'].includes(pathInfo.value.mode)
  || serviceRelayListenerIds(props.service).length > 0
))

const relayStageLabel = computed(() => {
  if (serviceNode.value) return serviceNode.value.name || findAgentName(serviceNode.value.agent_id, props.agents)
  if (props.service?.service_agent_id && props.service.service_agent_id !== entryAgentId.value) {
    return findAgentName(props.service.service_agent_id, props.agents)
  }
  const layers = Array.isArray(props.service?.routing?.relay_layers) ? props.service.routing.relay_layers : []
  if (layers.length > 1) return t('serviceCenter.topology.multiHopRelay', { count: layers.length })
  return t('serviceCenter.topology.relayHop')
})

const needsNotice = node => Boolean(node) && nodeSyncState(node) !== 'applied'
</script>

<style scoped>
.svc-topo {
  display: grid;
  gap: var(--space-3);
  grid-template-columns: minmax(0, 1fr);
  container: topology / inline-size;
  min-width: 0;
}

.svc-topo__flow {
  display: flex;
  align-items: start;
  gap: var(--space-5);
  font-size: var(--text-sm);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.svc-topo__group,
.svc-topo__node {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  justify-items: start;
  gap: var(--space-1);
  min-width: 0;
}

.svc-topo__group { gap: var(--space-3); }
.svc-topo__flow > .svc-topo__group,
.svc-topo__flow > .svc-topo__node { flex: 0 1 auto; max-width: 22rem; }
.svc-topo__flow > .svc-topo__node--backend { flex-shrink: 1; max-width: 26rem; }

.svc-topo__role,
.svc-topo__note {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-topo__retiring-state { font-size: var(--text-xs); color: var(--color-warning); }

.svc-topo__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-topo__node-link { max-width: 100%; text-decoration: none; }
.svc-topo__node-link:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-topo__backend {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.svc-topo__more {
  border: 0;
  padding: var(--space-1) 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

/* A line with an arrow head; the label of the link sits above it. */
.svc-topo__connector {
  flex: 1 1 6rem;
  display: grid;
  gap: var(--space-1);
  min-width: 4.5rem;
  max-width: 15rem;
}

.svc-topo__connector--plain { padding-top: calc(var(--text-xs) * 1.5 + var(--space-1)); }

.svc-topo__connector-tag {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0 var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.svc-topo__connector-tag [data-tone="warning"] { color: var(--color-warning); }

.svc-topo__line {
  position: relative;
  height: 1px;
  margin-block: 0.6rem;
  background: var(--color-border-strong);
}

.svc-topo__line::after {
  content: '';
  position: absolute;
  top: 50%;
  right: 0;
  width: 0.4rem;
  height: 0.4rem;
  border: solid var(--color-border-strong);
  border-width: 1px 1px 0 0;
  transform: translateY(-50%) rotate(45deg);
}

/* Use the space of the section, including on tablets with a visible sidebar. */
@container topology (max-width: 40rem) {
  .svc-topo__flow { flex-direction: column; align-items: stretch; gap: var(--space-2); }
  .svc-topo__flow > .svc-topo__group,
  .svc-topo__flow > .svc-topo__node { max-width: none; }

  .svc-topo__connector {
    flex: none;
    max-width: none;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--space-3);
    padding: 0 0 0 var(--space-1);
  }
  .svc-topo__connector-tag { grid-area: 1 / 2; justify-content: start; text-align: start; }
  .svc-topo__line { grid-area: 1 / 1; width: 1px; height: 1.25rem; margin: 0; }
  .svc-topo__line::after {
    top: auto;
    right: 50%;
    bottom: 0;
    transform: translateX(50%) rotate(135deg);
  }
  .svc-topo__node-link,
  .svc-topo__more { padding-block: var(--space-1); }
}
</style>
