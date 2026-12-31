<template>
  <div class="svc-topo" :class="{ 'svc-topo--compact': compact }" data-testid="service-topology-diagram">
    <ol class="svc-topo__flow" :aria-label="t('serviceCenter.topology.aria')">
      <li
        v-for="stage in stages"
        :key="stage.id"
        class="svc-topo__step"
        :data-stage="stage.id"
        :data-state="stage.state"
        :data-proto="stage.id === 'public' ? protocol.proto : undefined"
        :data-testid="stage.testId"
      >
        <span class="svc-topo__icon" aria-hidden="true"><span :class="stage.icon"></span></span>

        <div class="svc-topo__body">
          <div class="svc-topo__head">
            <span class="svc-topo__role">{{ stage.role }}</span>
            <span v-if="stage.id === 'public' && protocol.label" class="svc-topo__proto" :data-proto="protocol.proto">{{ protocol.label }}</span>
          </div>

          <!-- Public entry: address and certificate -->
          <template v-if="stage.id === 'public'">
            <code class="svc-topo__address" :title="publicEntryDisplay">
              <template v-for="(part, i) in breakableUrl(publicEntryDisplay)" :key="i"><wbr v-if="i" />{{ part }}</template>
            </code>
            <div v-if="certStateInfo" class="svc-topo__facts" data-testid="topology-cert-state">
              <StatusPill :status="certStateInfo.pillStatus" :label="certStateInfo.label" :title="certDisplay.title" size="sm" />
              <RouterLink
                v-if="certStateInfo.actionable && !compact"
                class="svc-topo__action"
                :to="certRoute"
                data-testid="topology-action-cert"
              >{{ t('serviceCenter.actions.fixCertificate') }}</RouterLink>
            </div>
            <span v-else-if="isPlainHttp" class="svc-topo__subtle">{{ t('serviceCenter.topology.httpPlain') }}</span>
          </template>

          <!-- Entry and service-side nodes -->
          <template v-else-if="stage.id !== 'backend'">
            <RouterLink v-if="stage.agentId" class="svc-topo__name" :to="serviceAgentRoute(service, stage.agentId, timeContext)">{{ stage.name }}</RouterLink>
            <strong v-else class="svc-topo__name">{{ stage.name }}</strong>
            <div v-if="stage.node" class="svc-topo__facts">
              <StatusPill :status="nodePillStatus(stage.node)" :label="nodeLabel(stage.node)" size="sm" />
              <!-- A chain can fail on a hop other than the named node. -->
              <RouterLink
                v-if="stage.node.agent_id !== stage.agentId"
                class="svc-topo__action"
                :to="serviceAgentRoute(service, stage.node.agent_id, timeContext)"
              >{{ stage.node.name || stage.node.agent_id }}</RouterLink>
            </div>

            <ol v-if="stage.id === 'relay' && relayLayers.length" class="svc-topo__layers" data-testid="topology-layers">
              <li v-for="layer in relayLayers" :key="layer.step">
                <span>{{ t('serviceCenter.topology.layer', { step: layer.step }) }}</span>
                <RouterLink
                  v-for="id in layer.listeners"
                  :key="id"
                  class="svc-topo__action"
                  :to="{ path: '/relay-listeners', query: { ...timeContext, service_id: String(service.id), search: '#id=' + id } }"
                  :aria-label="t('serviceCenter.topology.listener', { id, step: layer.step })"
                >#{{ id }}</RouterLink>
              </li>
            </ol>
            <!-- The entry being replaced keeps its own route until the cutover ends. -->
            <div
              v-if="stage.id === 'entry' && retiring"
              class="svc-topo__retiring"
              data-stage="retiring"
              :data-state="retiring.state"
              data-testid="topology-retiring-node"
            >
              <span
                class="svc-topo__fork"
                aria-hidden="true"
                data-testid="topology-svg-edge"
                data-edge-kind="fork"
              ></span>
              <div class="svc-topo__head">
                <span class="svc-topo__role">{{ t('serviceCenter.topology.retiringEntry') }}</span>
                <span class="svc-topo__proto">{{ t('serviceCenter.topology.parallelBadge') }}</span>
              </div>
              <RouterLink class="svc-topo__name" :to="serviceAgentRoute(service, retiring.id, timeContext)">{{ retiringName }}</RouterLink>
              <span class="svc-topo__state" :data-tone="retiring.tone"><StatusMark :tone="retiring.tone" />{{ retiring.label }}</span>
            </div>
          </template>

          <!-- Backends -->
          <template v-else>
            <ul v-if="backendEntries.length" class="svc-topo__backends">
              <li
                v-for="item in visibleBackends"
                :key="`${item.label}-${item.index}`"
                class="svc-topo__backend-item"
                :data-health="item.state"
                :data-index="item.index"
                data-testid="topology-backend-item"
              >
                <code class="svc-topo__address svc-topo__backend" :title="item.label">
                  <template v-for="(part, i) in breakableUrl(item.label)" :key="i"><wbr v-if="i" />{{ part }}</template>
                </code>
                <span class="svc-topo__state" :data-tone="backendTone(item)">
                  <StatusMark :tone="backendTone(item)" />
                  <span :class="{ 'svc-topo__backend-flag': item.state === 'unhealthy' }">{{ backendLabel(item) }}</span>
                  <span v-if="item.isolated">{{ t('serviceCenter.monitoring.isolatedBadge') }}</span>
                </span>
                <time v-if="item.checkedAt" class="svc-topo__checked" :datetime="item.checkedAt">
                  {{ t('serviceCenter.guide.lastChecked', { time: formatServiceTimestamp(item.checkedAt, locale) }) }}
                </time>
              </li>
            </ul>
            <button
              v-if="otherBackends > 0"
              type="button"
              class="svc-topo__more"
              :aria-expanded="showAll"
              @click="showAll = !showAll"
            >
              <span :class="showAll ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
              {{ showAll ? t('serviceCenter.topology.fewerBackends') : t('serviceCenter.topology.moreBackends', { count: otherBackends }) }}
            </button>
            <span v-if="!backendEntries.length" class="svc-topo__subtle">
              {{ t(isProxyEntry ? 'serviceCenter.common.proxyEntryNoBackend' : 'serviceCenter.common.noBackend') }}
            </span>
            <div v-if="attentionCount && !compact" class="svc-topo__facts">
              <button
                v-if="canWrite && canDiagnose"
                type="button"
                class="svc-topo__action"
                data-testid="topology-action-diagnose"
                @click="$emit('diagnose')"
              >{{ t('serviceCenter.actions.runDiagnostics') }}</button>
              <RouterLink
                class="svc-topo__action"
                :to="{ path: '/logs', query: { ...timeContext, service_id: String(service.id) } }"
                data-testid="topology-action-logs"
              >{{ t('serviceCenter.links.viewAccessLogs') }}</RouterLink>
            </div>
          </template>
        </div>

        <!-- Line to the next stage. Its colour and dashes repeat the text. -->
        <div
          v-if="stage.hop"
          class="svc-topo__connector"
          :data-hop="stage.hop.id"
          :data-state="stage.hop.state"
          :data-tone="stage.hop.tone"
          data-testid="topology-hop"
        >
          <span class="svc-topo__line" aria-hidden="true" data-testid="topology-svg-edge" data-edge-kind="straight"></span>
          <span class="svc-topo__hop">
            <span class="svc-topo__state" :data-tone="stage.hop.tone">
              <StatusMark :tone="stage.hop.tone" />
              <span data-testid="topology-hop-state">{{ stage.hop.label }}</span>
            </span>
            <span
              v-if="stage.hop.id === transportHopId"
              class="svc-topo__transport"
              :data-testid="transportInfo.label ? 'overview-transport-badge' : 'overview-path-badge'"
            >{{ transportLabel }}</span>
            <!-- Measured by the backend probe, so it belongs to the last hop. -->
            <span
              v-if="stage.hop.latency"
              class="svc-topo__transport"
              :data-tone="stage.hop.latency.high ? 'warning' : 'ok'"
              data-testid="overview-rtt-badge"
            >{{ stage.hop.latency.label }} <span class="svc-topo__ms">{{ stage.hop.latency.ms }} ms</span></span>
          </span>
        </div>
      </li>
    </ol>

    <p v-if="!pathInfo.determined && pathInfo.reason" class="svc-topo__note" data-testid="topology-undetermined-note">
      {{ pathInfo.reason }}
    </p>
  </div>
</template>

<script setup>
// The route a request takes from the public entry to the backend. Line states
// come from serviceRoute.js: green only with evidence, grey while unknown.
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { StatusMark, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import {
  formatServiceTimestamp,
  isHttpsWebService,
  serviceAgentRoute,
  serviceBackendEntries,
  serviceCanDiagnose,
  serviceCertificateDisplay,
  serviceCertificateRoute,
  serviceClientAddress,
  serviceNodeName,
  servicePathInfo,
  serviceProtocolBadge,
  serviceRelayHopCount,
  serviceRelayListenerIds,
  serviceTransportInfo
} from '../list/servicePresenter.js'
import { nodePillStatus, nodeStateLabel, nodeSyncState } from './serviceHealth.js'
import { routeEntryNode, routeHasRelay, routeProblemNode, routeRelayNodes, serviceRetiringEntry, serviceRouteHops } from './serviceRoute.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  timeContext: { type: Object, default: () => ({}) },
  // Always vertical and without actions, for the side panel.
  compact: { type: Boolean, default: false }
})

defineEmits(['diagnose'])

const { t, locale } = useI18n()
const { canWrite } = useResourceAccess()
const showAll = ref(false)
watch(() => props.service.id, () => { showAll.value = false })

const protocol = computed(() => serviceProtocolBadge(props.service, t))
const pathInfo = computed(() => servicePathInfo(props.service, t))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))
const transportLabel = computed(() => (
  transportInfo.value.mode === 'direct' ? t('serviceCenter.path.direct') : transportInfo.value.label || pathInfo.value.label
))

const entryAddress = computed(() => serviceClientAddress(props.service, props.agents, t))
// Show the hostname without duplicating the header link.
const publicEntryDisplay = computed(() => {
  if (props.service?.kind === 'web') {
    const raw = String(props.service?.entry?.frontend_url || '').trim()
    if (!raw) return ''
    try {
      const parsed = new URL(raw)
      return parsed.port ? `${parsed.hostname}:${parsed.port}` : parsed.hostname
    } catch {
      return raw.replace(/^https?:\/\//i, '')
    }
  }
  return entryAddress.value.display
})
const isHttps = computed(() => isHttpsWebService(props.service))
const isPlainHttp = computed(() => props.service?.kind === 'web' && String(props.service?.entry?.frontend_url || '').toLowerCase().startsWith('http://'))
const publicEntryIcon = computed(() => {
  if (props.service?.kind === 'port') return 'i-ph-plugs-connected'
  return isHttps.value ? 'i-ph-lock-simple' : 'i-ph-globe-simple'
})

const certDisplay = computed(() => serviceCertificateDisplay(props.service, t))
const certRoute = computed(() => serviceCertificateRoute(props.service, props.timeContext))
const certStateInfo = computed(() => {
  if (!isHttps.value || !certDisplay.value.applicable) return null
  const { state, tone, days } = certDisplay.value
  if (state === 'error') return { tone: 'danger', pillStatus: 'failed', label: t('serviceCenter.topology.certError'), actionable: true }
  if (state === 'pending') return { tone: 'info', pillStatus: 'pending', label: t('serviceCenter.topology.certPending'), actionable: false }
  if (state !== 'ready') return null
  if (tone === 'danger') return { tone, pillStatus: 'failed', label: t('serviceCenter.topology.certExpired'), actionable: true }
  if (tone === 'warning') {
    return { tone, pillStatus: 'warning', label: t('serviceCenter.topology.certExpiring', { days: Math.max(0, days ?? 0) }), actionable: true }
  }
  return { tone: 'success', pillStatus: 'active', label: t('serviceCenter.topology.certReady'), actionable: false }
})

// Keep the original backend index for repairs. A collapsed group can hide
// extra successful/unknown targets, never a failure or a policy warning.
const priority = item => item.state === 'unhealthy' ? 0 : item.unexpected ? 1 : 2
const backendEntries = computed(() => serviceBackendEntries(props.service, t).sort((a, b) => priority(a) - priority(b)))
const attentionCount = computed(() => backendEntries.value.filter(item => priority(item) < 2).length)
const firstGroup = computed(() => Math.max(3, attentionCount.value))
const otherBackends = computed(() => backendEntries.value.length - firstGroup.value)
const visibleBackends = computed(() => showAll.value ? backendEntries.value : backendEntries.value.slice(0, firstGroup.value))
const isProxyEntry = computed(() => props.service?.kind === 'port' && props.service?.entry?.listen_mode === 'proxy')
const hasUnhealthyBackend = computed(() => backendEntries.value.some((item) => item.state === 'unhealthy'))
const canDiagnose = computed(() => serviceCanDiagnose(props.service))

const entryAgentId = computed(() => String(props.service?.entry_agent_id || '').trim())
const serviceAgentId = computed(() => {
  const id = String(props.service?.service_agent_id || '').trim()
  return id === entryAgentId.value ? '' : id
})
const entryNode = computed(() => routeEntryNode(props.service))
// What the relay stage names and whose state it shows, always the same node:
// the one that needs a look, else the service node. A chain is named by its
// number of hops, and the node behind the state is linked next to it.
// An ordered layer can list alternative listeners. Node reports are an
// unordered set and cannot identify which listener carried the request.
const relayLayers = computed(() => {
  const layers = props.service.routing?.relay_layers
  if (!Array.isArray(layers) || (layers.length < 2 && pathInfo.value.mode !== 'custom')) return []
  return layers.map((layer, index) => ({
    step: index + 1,
    listeners: Array.isArray(layer) ? [...new Set(layer.map(Number).filter(id => Number.isSafeInteger(id) && id > 0))] : []
  })).filter(layer => layer.listeners.length)
})
const relayStage = computed(() => {
  const nodes = routeRelayNodes(props.service)
  const target = nodes.find((node) => node.agent_id === serviceAgentId.value)
  const node = routeProblemNode(nodes) || target || nodes[0] || null
  const hopCount = serviceRelayListenerIds(props.service).length ? serviceRelayHopCount(props.service) : 0
  const chain = pathInfo.value.mode === 'custom' || hopCount > 1
  const agentId = chain ? '' : node?.agent_id || serviceAgentId.value
  let name = serviceNodeName(props.service, agentId, props.agents)
  if (!name) name = chain && hopCount ? t('serviceCenter.topology.multiHopRelay', { count: hopCount }) : t('serviceCenter.topology.relayHop')
  return { node, agentId, name, isServiceNode: Boolean(agentId) && agentId === serviceAgentId.value }
})

const retiring = computed(() => serviceRetiringEntry(props.service, t))
const retiringName = computed(() => serviceNodeName(props.service, retiring.value?.id, props.agents))

const NODE_STATES = { applied: 'default', unknown: 'default', pending: 'info', blocked: 'warning' }
const nodeState = (node) => (node ? NODE_STATES[nodeSyncState(node)] || 'danger' : 'default')
const nodeLabel = (node) => (nodeSyncState(node) === 'applied' ? t('serviceCenter.topology.online') : nodeStateLabel(node, t))

const hops = computed(() => Object.fromEntries(serviceRouteHops(props.service, t).map((hop) => [hop.id, hop])))
const transportHopId = computed(() => (hops.value.relay ? 'relay' : 'backend'))

const stages = computed(() => {
  const list = []
  if (publicEntryDisplay.value) {
    list.push({
      id: 'public',
      testId: 'topology-public-entry',
      icon: publicEntryIcon.value,
      role: t(entryAddress.value.loopback ? 'serviceCenter.guide.loopbackLabel' : 'serviceCenter.topology.publicEntry'),
      state: ['danger', 'warning'].includes(certStateInfo.value?.tone) ? certStateInfo.value.tone : 'default',
      hop: hops.value.public
    })
  }
  list.push({
    id: 'entry',
    testId: 'topology-entry-node',
    icon: 'i-ph-hard-drives',
    role: t('serviceCenter.topology.entryNode'),
    agentId: entryAgentId.value,
    name: serviceNodeName(props.service, entryAgentId.value, props.agents) || '—',
    node: entryNode.value,
    state: nodeState(entryNode.value),
    hop: hops.value.relay || hops.value.backend
  })
  if (routeHasRelay(props.service)) {
    list.push({
      id: 'relay',
      testId: 'topology-relay-node',
      icon: relayStage.value.isServiceNode ? 'i-ph-desktop-tower' : 'i-ph-git-branch',
      role: t(relayStage.value.isServiceNode ? 'serviceCenter.topology.serviceNode' : 'serviceCenter.topology.customRelay'),
      agentId: relayStage.value.agentId,
      name: relayStage.value.name,
      node: relayStage.value.node,
      state: nodeState(relayStage.value.node),
      hop: hops.value.backend
    })
  }
  list.push({
    id: 'backend',
    testId: 'topology-backend-node',
    icon: isProxyEntry.value ? 'i-ph-shield-check' : 'i-ph-cube',
    role: t('serviceCenter.topology.backend'),
    state: hasUnhealthyBackend.value ? 'danger' : attentionCount.value ? 'warning' : 'default'
  })
  return list
})

function backendTone({ state, unexpected }) {
  if (unexpected && state !== 'unhealthy') return 'warning'
  if (state === 'healthy') return 'success'
  return state === 'unhealthy' ? 'danger' : 'neutral'
}

function backendLabel({ state, detail, source, timeout, stale, unexpected }) {
  if (stale) return t('serviceCenter.guide.backendStale')
  if (unexpected && state !== 'unhealthy') return [detail, t('serviceCenter.topology.hops.backendWarning')].join(' · ')
  if (state === 'healthy') return [detail, t(source === 'probe' ? 'serviceCenter.topology.backendReachable' : 'serviceCenter.topology.backendHealthy')].filter(Boolean).join(' · ')
  if (state === 'unhealthy') return detail || t('serviceCenter.topology.backendUnhealthy')
  return detail || t(timeout ? 'serviceCenter.topology.backendTimeout' : 'serviceCenter.topology.backendUnknown')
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

/* Vertical by default: narrow containers and the side panel. */
.svc-topo__flow {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--text-sm);
  line-height: 1.45;
  min-width: 0;
}

.svc-topo__step {
  display: grid;
  grid-template-columns: var(--topo-icon) minmax(0, 1fr);
  column-gap: var(--space-3);
  min-width: 0;
  --topo-icon: 2rem;
  --topo-accent: var(--color-border-strong);
}

.svc-topo__icon {
  grid-area: 1 / 1;
  display: grid;
  place-items: center;
  width: var(--topo-icon);
  height: var(--topo-icon);
  box-sizing: border-box;
  border: 1.5px solid var(--topo-accent);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: 1rem;
}

.svc-topo__step[data-state="danger"] { --topo-accent: var(--color-danger-mark); }
.svc-topo__step[data-state="danger"] > .svc-topo__icon { color: var(--color-danger-text); }
.svc-topo__step[data-state="warning"] { --topo-accent: var(--color-warning-mark); }
.svc-topo__step[data-state="info"] { --topo-accent: var(--color-info-mark); }

.svc-topo__body {
  grid-area: 1 / 2;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  align-content: start;
  gap: var(--space-1);
  min-width: 0;
  padding-block-start: 0.375rem;
}

.svc-topo__head,
.svc-topo__facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.svc-topo__role,
.svc-topo__note,
.svc-topo__subtle {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-topo__proto {
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.125rem;
  white-space: nowrap;
}

.svc-topo__address {
  max-width: 100%;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.5;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-topo__name {
  max-width: 100%;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  text-decoration: none;
  overflow-wrap: break-word;
  word-break: normal;
}

a.svc-topo__name:is(:hover, :focus-visible) {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-topo__layers {
  display: grid;
  gap: var(--space-1);
  margin: var(--space-1) 0 0;
  padding: 0;
  list-style: none;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.svc-topo__layers li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
}

.svc-topo__layers a { min-height: 1.75rem; }

/* Status shape with its text. */
.svc-topo__state {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  overflow-wrap: break-word;
  word-break: normal;
}
.svc-topo__state[data-tone="danger"] { color: var(--color-danger-text); }
.svc-topo__state :deep(.status-mark) { --status-mark-size: 0.625rem; }

.svc-topo__checked {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.svc-topo__backends {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  width: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-topo__backend-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  min-width: 0;
}

.svc-topo__failures {
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.svc-topo__more,
.svc-topo__action {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.75rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-align: start;
  text-decoration: none;
  overflow-wrap: break-word;
  word-break: normal;
  cursor: pointer;
}

.svc-topo__more:hover,
.svc-topo__action:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

/* Line and label are cells of the step, so they line up across stages. */
.svc-topo__connector {
  display: contents;
  --edge-color: var(--color-neutral-mark);
  --edge-style: dashed;
}
.svc-topo__connector[data-state="ok"] {
  --edge-color: var(--color-success-mark);
  --edge-style: solid;
}
.svc-topo__connector[data-state="failed"] { --edge-color: var(--color-danger-mark); }

.svc-topo__line {
  grid-area: 1 / 1 / 3 / 2;
  justify-self: center;
  margin-block-start: var(--topo-icon);
  border-inline-start: 2px var(--edge-style) var(--edge-color);
}

.svc-topo__hop {
  grid-area: 2 / 2;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 var(--space-2);
  min-width: 0;
  padding-block: var(--space-2) var(--space-4);
}

.svc-topo__transport {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.svc-topo__ms { white-space: nowrap; }
.svc-topo__transport[data-tone="warning"] {
  color: var(--color-warning-text);
  font-weight: var(--font-medium);
}

.svc-topo__retiring {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  gap: var(--space-1);
  max-width: 100%;
  margin-block-start: var(--space-2);
  padding-inline-start: var(--space-3);
  --fork-color: var(--color-neutral-mark);
}
.svc-topo__retiring[data-state="failed"] { --fork-color: var(--color-danger-mark); }
.svc-topo__fork {
  position: absolute;
  inset: 0 auto 0 0;
  border-inline-start: 2px dashed var(--fork-color);
}

/* Horizontal route: label, line with icons, then the stage below it. */
@container topology (min-width: 44rem) {
  .svc-topo:not(.svc-topo--compact) .svc-topo__flow {
    grid-auto-flow: column;
    grid-template-columns: none;
    grid-auto-columns: minmax(0, 1fr);
    grid-template-rows: auto auto auto;
  }
  .svc-topo:not(.svc-topo--compact) .svc-topo__step {
    grid-row: span 3;
    grid-template-rows: subgrid;
    column-gap: 0;
  }
  .svc-topo:not(.svc-topo--compact) .svc-topo__icon { grid-area: 2 / 1; }
  .svc-topo:not(.svc-topo--compact) .svc-topo__body {
    grid-area: 3 / 1 / 4 / 3;
    padding-block-start: var(--space-2);
    padding-inline-end: var(--space-4);
  }
  .svc-topo:not(.svc-topo--compact) .svc-topo__step:last-child .svc-topo__body { padding-inline-end: 0; }
  .svc-topo:not(.svc-topo--compact) .svc-topo__line {
    grid-area: 2 / 2;
    align-self: center;
    justify-self: stretch;
    margin: 0;
    border-inline-start: 0;
    border-block-start: 2px var(--edge-style) var(--edge-color);
  }
  .svc-topo:not(.svc-topo--compact) .svc-topo__hop {
    grid-area: 1 / 2;
    flex-direction: column;
    align-items: center;
    align-self: end;
    padding: 0 var(--space-2);
    margin-block-end: calc(-1 * var(--space-1-5));
    text-align: center;
  }
}
</style>
