<template>
  <div
    class="svc-topo"
    :class="{
      'svc-topo--compact': compact,
      'svc-topo--parallel': hasParallelCutover
    }"
    data-testid="service-topology-diagram"
  >
    <div class="svc-topo__flow" role="list" :aria-label="t('serviceCenter.topology.aria')">
      <!-- Stage 1: Public Entry (Domain / Port + Protocol & HTTPS Cert state) -->
      <div
        v-if="showPublicEntry"
        class="svc-topo__node svc-topo__node--entry-public"
        data-stage="public"
        :data-proto="protocol.proto"
        :data-state="publicEntryState"
        role="listitem"
        data-testid="topology-public-entry"
      >
        <div class="svc-topo__head">
          <span class="svc-topo__icon" aria-hidden="true">
            <span :class="publicEntryIcon"></span>
          </span>
          <span class="svc-topo__role">{{ t(entryAddress.loopback ? 'serviceCenter.guide.loopbackLabel' : 'serviceCenter.topology.publicEntry') }}</span>
          <span
            v-if="protocol.label"
            class="svc-topo__proto"
            :class="[`svc-topo__proto--${protocol.tone}`, `svc-topo__proto--${protocol.proto}`]"
            :data-proto="protocol.proto"
          >{{ protocol.label }}</span>
        </div>

        <code class="svc-topo__entry-host" :title="publicEntryDisplay">
          <template v-for="(part, i) in breakableUrl(publicEntryDisplay)" :key="i"><wbr v-if="i" />{{ part }}</template>
        </code>

        <div v-if="certStateInfo" class="svc-topo__cert" data-testid="topology-cert-state">
          <span
            v-if="certStateInfo.tone === 'success'"
            class="svc-topo__cert-ok"
            :title="certDisplay.title"
          >
            <span class="svc-topo__dot svc-topo__dot--success" aria-hidden="true"></span>
            <span>{{ certStateInfo.label }}</span>
          </span>
          <template v-else>
            <StatusPill :status="certStateInfo.pillStatus" :label="certStateInfo.label" size="sm" />
            <RouterLink
              v-if="certStateInfo.actionable && !compact"
              class="svc-topo__inline-action"
              :to="certRoute"
              data-testid="topology-action-cert"
            >
              {{ t('serviceCenter.actions.fixCertificate') }}
            </RouterLink>
          </template>
        </div>
        <span v-else-if="isPlainHttp" class="svc-topo__subtle">
          {{ t('serviceCenter.topology.httpPlain') }}
        </span>
      </div>

      <!-- Edge 1: Public Entry -> Entry Node (+ parallel retiring fork Bezier) -->
      <div
        v-if="showPublicEntry"
        class="svc-topo__connector svc-topo__connector--short"
        :class="{ 'svc-topo__connector--fork': hasParallelCutover }"
        :data-tone="publicEdgeTone"
        aria-hidden="true"
      >
        <div v-if="!compact" class="svc-topo__svg-wrap">
          <svg
            v-if="hasParallelCutover"
            class="svc-topo__edge-svg svc-topo__edge-svg--fork"
            viewBox="0 0 48 160"
            preserveAspectRatio="none"
            data-testid="topology-svg-edge"
            data-edge-kind="fork"
          >
            <path class="svc-topo__svg-track" d="M 0,80 C 20,80 24,38 45,38" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-flow" d="M 0,80 C 20,80 24,38 45,38" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-branch-secondary" d="M 0,80 C 20,80 24,122 45,122" vector-effect="non-scaling-stroke" />
          </svg>
          <svg
            v-else
            class="svc-topo__edge-svg svc-topo__edge-svg--straight"
            viewBox="0 0 40 16"
            preserveAspectRatio="none"
            data-testid="topology-svg-edge"
            data-edge-kind="straight"
          >
            <path class="svc-topo__svg-track" d="M 0,8 L 36,8" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-flow" d="M 0,8 L 36,8" vector-effect="non-scaling-stroke" />
          </svg>
          <template v-if="hasParallelCutover">
            <span class="svc-topo__arrow-tip svc-topo__arrow-tip--top"></span>
            <span class="svc-topo__arrow-tip svc-topo__arrow-tip--bottom svc-topo__arrow-tip--secondary"></span>
          </template>
          <span v-else class="svc-topo__arrow-tip svc-topo__arrow-tip--mid"></span>
        </div>
        <span class="svc-topo__line"></span>
      </div>

      <!-- Stage 2: Entry node, plus the retiring entry during parallel cutover -->
      <div class="svc-topo__group" role="listitem">
        <div
          class="svc-topo__node"
          data-stage="entry"
          :data-state="entryNodeState"
          data-testid="topology-entry-node"
        >
          <div class="svc-topo__head">
            <span class="svc-topo__icon" aria-hidden="true">
              <span class="i-ph-hard-drives"></span>
            </span>
            <span class="svc-topo__role">{{ t('serviceCenter.topology.entryNode') }}</span>
            <span
              v-if="entryNode && !needsNotice(entryNode)"
              class="svc-topo__dot svc-topo__dot--success"
              aria-hidden="true"
            ></span>
          </div>
          <RouterLink
            v-if="entryAgentId"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, entryAgentId)"
          >
            {{ entryNodeLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ entryNodeLabel }}</strong>
          <div v-if="needsNotice(entryNode)" class="svc-topo__node-alert">
            <StatusPill :status="nodePillStatus(entryNode)" :label="nodeStateLabel(entryNode, t)" size="sm" />
          </div>
        </div>

        <div
          v-if="cutoverOldNodeLabel"
          class="svc-topo__node svc-topo__node--retiring"
          data-stage="retiring"
          data-state="info"
          data-testid="topology-retiring-node"
        >
          <div class="svc-topo__head">
            <span class="svc-topo__icon" aria-hidden="true">
              <span class="i-ph-arrows-merge"></span>
            </span>
            <span class="svc-topo__role" :title="t('serviceCenter.topology.retiringEntry')">{{ t('serviceCenter.topology.retiringEntry') }}</span>
            <span class="svc-topo__proto svc-topo__proto--primary">{{ t('serviceCenter.topology.parallelBadge') }}</span>
          </div>
          <RouterLink class="svc-topo__label svc-topo__node-link" :to="serviceAgentRoute(service, cutoverOldAgentId)">
            {{ cutoverOldNodeLabel }}
          </RouterLink>
          <span class="svc-topo__retiring-state">
            {{ service.cutover?.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
          </span>
        </div>
      </div>

      <!-- Edge 2: Transport mode & observed RTT capsule (with merge Beziers on parallel cutover) -->
      <div
        class="svc-topo__connector svc-topo__connector--transport"
        :class="{ 'svc-topo__connector--merge': hasParallelCutover }"
        :data-tone="transportConnectorTone"
        role="listitem"
      >
        <span class="svc-topo__connector-tag">
          <span class="svc-topo__connector-pill">
            <span class="svc-topo__connector-icon" :class="transportIcon" aria-hidden="true"></span>
            <span :data-testid="transportInfo.label ? 'overview-transport-badge' : 'overview-path-badge'">{{ transportLabel }}</span>
            <span
              v-if="transportInfo.rttMs"
              class="svc-topo__rtt"
              :title="t('serviceCenter.overview.rttLabel')"
              :data-tone="transportInfo.rttMs >= 150 ? 'warning' : 'ok'"
              data-testid="overview-rtt-badge"
            >{{ transportInfo.rttMs }} ms</span>
          </span>
        </span>
        <div v-if="!compact" class="svc-topo__svg-wrap" aria-hidden="true">
          <svg
            v-if="hasParallelCutover"
            class="svc-topo__edge-svg svc-topo__edge-svg--merge"
            viewBox="0 0 160 160"
            preserveAspectRatio="none"
            data-testid="topology-svg-edge"
            data-edge-kind="merge"
          >
            <path class="svc-topo__svg-track" d="M 0,38 C 60,38 96,80 156,80" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-flow" d="M 0,38 C 60,38 96,80 156,80" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-branch-secondary" d="M 0,122 C 60,122 96,80 156,80" vector-effect="non-scaling-stroke" />
          </svg>
          <svg
            v-else
            class="svc-topo__edge-svg svc-topo__edge-svg--straight"
            viewBox="0 0 140 16"
            preserveAspectRatio="none"
            data-testid="topology-svg-edge"
            data-edge-kind="straight"
          >
            <path class="svc-topo__svg-track" d="M 0,8 L 136,8" vector-effect="non-scaling-stroke" />
            <path class="svc-topo__svg-flow" d="M 0,8 L 136,8" vector-effect="non-scaling-stroke" />
          </svg>
          <span class="svc-topo__arrow-tip svc-topo__arrow-tip--mid"></span>
        </div>
        <span class="svc-topo__line" aria-hidden="true"></span>
      </div>

      <!-- Stage 3: Service-side node or custom Relay chain -->
      <template v-if="showRelayStage">
        <div
          class="svc-topo__node"
          data-stage="relay"
          :data-state="serviceNodeState"
          role="listitem"
          data-testid="topology-relay-node"
        >
          <div class="svc-topo__head">
            <span class="svc-topo__icon" aria-hidden="true">
              <span :class="isCustomRelay ? 'i-ph-git-branch' : 'i-ph-desktop-tower'"></span>
            </span>
            <span class="svc-topo__role">
              {{ isCustomRelay ? t('serviceCenter.topology.customRelay') : t('serviceCenter.topology.serviceNode') }}
            </span>
            <span
              v-if="serviceNode && !needsNotice(serviceNode)"
              class="svc-topo__dot svc-topo__dot--success"
              aria-hidden="true"
            ></span>
          </div>
          <RouterLink
            v-if="serviceNode?.agent_id"
            class="svc-topo__label svc-topo__node-link"
            :to="serviceAgentRoute(service, serviceNode.agent_id)"
          >
            {{ relayStageLabel }}
          </RouterLink>
          <strong v-else class="svc-topo__label">{{ relayStageLabel }}</strong>
          <div v-if="needsNotice(serviceNode)" class="svc-topo__node-alert">
            <StatusPill :status="nodePillStatus(serviceNode)" :label="nodeStateLabel(serviceNode, t)" size="sm" />
          </div>
        </div>
        <div
          class="svc-topo__connector svc-topo__connector--short"
          :data-tone="backendEdgeTone"
          aria-hidden="true"
        >
          <div v-if="!compact" class="svc-topo__svg-wrap">
            <svg
              class="svc-topo__edge-svg svc-topo__edge-svg--straight"
              viewBox="0 0 40 16"
              preserveAspectRatio="none"
              data-testid="topology-svg-edge"
              data-edge-kind="straight"
            >
              <path class="svc-topo__svg-track" d="M 0,8 L 36,8" vector-effect="non-scaling-stroke" />
              <path class="svc-topo__svg-flow" d="M 0,8 L 36,8" vector-effect="non-scaling-stroke" />
            </svg>
            <span class="svc-topo__arrow-tip svc-topo__arrow-tip--mid"></span>
          </div>
          <span class="svc-topo__line"></span>
        </div>
      </template>

      <!-- Stage 4: Backends & Health -->
      <div
        class="svc-topo__node svc-topo__node--backend"
        data-stage="backend"
        :data-state="backendStageState"
        role="listitem"
        data-testid="topology-backend-node"
      >
        <div class="svc-topo__head">
          <span class="svc-topo__icon" aria-hidden="true">
            <span :class="isProxyEntry ? 'i-ph-shield-check' : 'i-ph-cube'"></span>
          </span>
          <span class="svc-topo__role">{{ t('serviceCenter.topology.backend') }}</span>
        </div>

        <ul v-if="backendEntries.length" class="svc-topo__backends">
          <li
            v-for="item in visibleBackends"
            :key="`${item.label}-${item.index}`"
            class="svc-topo__backend-item"
            :data-health="item.state"
            data-testid="topology-backend-item"
          >
            <span
              class="svc-topo__dot"
              :class="`svc-topo__dot--${backendDotTone(item.state)}`"
              :title="backendHealthLabel(item.state)"
              :aria-label="backendHealthLabel(item.state)"
              role="img"
            ></span>
            <code class="svc-topo__backend" :title="item.label">
              <template v-for="(part, i) in breakableUrl(item.label)" :key="i"><wbr v-if="i" />{{ part }}</template>
            </code>
            <span
              v-if="item.state === 'unhealthy'"
              class="svc-topo__backend-flag"
            >{{ item.detail || t('serviceCenter.topology.backendUnhealthy') }}</span>
          </li>
        </ul>

        <button
          v-if="backendEntries.length > 3"
          type="button"
          class="svc-topo__more"
          :aria-expanded="showAll"
          @click="showAll = !showAll"
        >
          <span :class="showAll ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
          {{ showAll ? t('serviceCenter.topology.fewerBackends') : t('serviceCenter.topology.moreBackends', { count: backendEntries.length - 3 }) }}
          <span v-if="!showAll && hiddenFailures" class="svc-topo__failures">
            {{ t('serviceCenter.topology.hiddenFailures', { count: hiddenFailures }) }}
          </span>
        </button>

        <span v-if="!backendEntries.length" class="svc-topo__subtle">
          {{ t(isProxyEntry ? 'serviceCenter.common.proxyEntryNoBackend' : 'serviceCenter.common.noBackend') }}
        </span>

        <div v-if="hasUnhealthyBackend && !compact" class="svc-topo__inline-actions">
          <button
            v-if="canDiagnose"
            type="button"
            class="svc-topo__inline-action"
            data-testid="topology-action-diagnose"
            @click="$emit('diagnose')"
          >
            {{ t('serviceCenter.actions.runDiagnostics') }}
          </button>
          <RouterLink
            class="svc-topo__inline-action"
            :to="{ path: '/logs', query: { service_id: String(service.id) } }"
            data-testid="topology-action-logs"
          >
            {{ t('serviceCenter.links.viewAccessLogs') }}
          </RouterLink>
        </div>
      </div>
    </div>

    <p v-if="!pathInfo.determined && pathInfo.reason" class="svc-topo__note" data-testid="topology-undetermined-note">
      {{ pathInfo.reason }}
    </p>
  </div>
</template>

<script setup>
// The diagram follows the request from the public entry to the backend.
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  isHttpsWebService,
  serviceAgentRoute,
  serviceBackendEntries,
  serviceCanDiagnose,
  serviceCertificateDisplay,
  serviceCertificateRoute,
  serviceClientAddress,
  servicePathInfo,
  serviceProtocolBadge,
  serviceRelayListenerIds,
  serviceTransportInfo
} from '../list/servicePresenter.js'
import { nodePillStatus, nodeStateLabel, nodeSyncState } from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  compact: { type: Boolean, default: false }
})

defineEmits(['diagnose'])

const { t } = useI18n()
const showAll = ref(false)
watch(() => props.service.id, () => { showAll.value = false })

const protocol = computed(() => serviceProtocolBadge(props.service, t))
const pathInfo = computed(() => servicePathInfo(props.service, t))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))
const transportLabel = computed(() => (
  transportInfo.value.mode === 'direct' ? t('serviceCenter.path.direct') : transportInfo.value.label || pathInfo.value.label
))
const transportIcon = computed(() => {
  if (transportInfo.value.mode === 'quic' || transportInfo.value.accelerated) return 'i-ph-lightning'
  if (['relay', 'custom'].includes(pathInfo.value.mode) || ['tls_tcp', 'mixed'].includes(transportInfo.value.mode)) {
    return 'i-ph-arrows-left-right'
  }
  return 'i-ph-arrow-right'
})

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
const showPublicEntry = computed(() => Boolean(publicEntryDisplay.value))
const isHttps = computed(() => isHttpsWebService(props.service))
const isPlainHttp = computed(() => props.service?.kind === 'web' && String(props.service?.entry?.frontend_url || '').toLowerCase().startsWith('http://'))
const publicEntryIcon = computed(() => {
  if (props.service?.kind === 'port') return 'i-ph-plugs-connected'
  return isHttps.value ? 'i-ph-lock-simple' : 'i-ph-globe-simple'
})

const certDisplay = computed(() => serviceCertificateDisplay(props.service, t))
const certRoute = computed(() => serviceCertificateRoute(props.service))
const certStateInfo = computed(() => {
  if (!isHttps.value || !certDisplay.value.applicable) return null
  const { state, tone, days } = certDisplay.value
  if (state === 'error') {
    return { tone: 'danger', pillStatus: 'failed', label: t('serviceCenter.topology.certError'), actionable: true }
  }
  if (state === 'pending') {
    return { tone: 'info', pillStatus: 'pending', label: t('serviceCenter.topology.certPending'), actionable: false }
  }
  if (state === 'ready' && tone === 'danger') {
    return { tone: 'danger', pillStatus: 'failed', label: t('serviceCenter.topology.certExpired'), actionable: true }
  }
  if (state === 'ready' && tone === 'warning') {
    return { tone: 'warning', pillStatus: 'warning', label: t('serviceCenter.topology.certExpiring', { days: Math.max(0, days ?? 0) }), actionable: true }
  }
  if (state === 'ready') {
    return { tone: 'success', pillStatus: 'active', label: t('serviceCenter.topology.certReady'), actionable: false }
  }
  return null
})

const publicEntryState = computed(() => {
  if (certStateInfo.value?.tone === 'danger') return 'danger'
  if (certStateInfo.value?.tone === 'warning') return 'warning'
  return 'default'
})

const backendEntries = computed(() => serviceBackendEntries(props.service, t))
const visibleBackends = computed(() => (showAll.value ? backendEntries.value : backendEntries.value.slice(0, 3)))
const hiddenFailures = computed(() => backendEntries.value.slice(3).filter(item => item.state === 'unhealthy').length)
const isProxyEntry = computed(() => props.service?.kind === 'port' && props.service?.entry?.listen_mode === 'proxy')
const hasUnhealthyBackend = computed(() => backendEntries.value.some((item) => item.state === 'unhealthy'))
const canDiagnose = computed(() => serviceCanDiagnose(props.service))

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
const hasParallelCutover = computed(() => Boolean(cutoverOldNodeLabel.value))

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

const needsNotice = (node) => Boolean(node) && nodeSyncState(node) !== 'applied'

function stageStateForNode(node) {
  if (!needsNotice(node)) return 'default'
  const sync = nodeSyncState(node)
  if (['failed', 'offline', 'missing'].includes(sync)) return 'danger'
  if (sync === 'blocked') return 'warning'
  return 'info'
}

const entryNodeState = computed(() => stageStateForNode(entryNode.value))
const serviceNodeState = computed(() => stageStateForNode(serviceNode.value))
const backendStageState = computed(() => (hasUnhealthyBackend.value ? 'danger' : 'default'))

const publicEdgeTone = computed(() => {
  if (publicEntryState.value === 'danger' || entryNodeState.value === 'danger') return 'danger'
  if (publicEntryState.value === 'warning' || entryNodeState.value === 'warning') return 'warning'
  return 'default'
})

const transportConnectorTone = computed(() => {
  if (entryNodeState.value === 'danger' || serviceNodeState.value === 'danger' || (!showRelayStage.value && hasUnhealthyBackend.value)) {
    return 'danger'
  }
  if (!pathInfo.value.determined || (transportInfo.value.rttMs && transportInfo.value.rttMs >= 150)) return 'warning'
  if (['relay', 'custom'].includes(pathInfo.value.mode) || transportInfo.value.accelerated) return 'primary'
  return 'default'
})

const backendEdgeTone = computed(() => {
  if (serviceNodeState.value === 'danger' || hasUnhealthyBackend.value) return 'danger'
  return 'default'
})

function backendDotTone(state) {
  if (state === 'healthy') return 'success'
  if (state === 'unhealthy') return 'danger'
  return 'neutral'
}

function backendHealthLabel(state) {
  if (state === 'healthy') return t('serviceCenter.topology.backendHealthy')
  if (state === 'unhealthy') return t('serviceCenter.topology.backendUnhealthy')
  return t('serviceCenter.topology.backendUnknown')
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

/* Engineering blueprint dot-grid canvas in full topology mode */
.svc-topo:not(.svc-topo--compact) {
  padding: var(--space-4);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-default);
  background-color: var(--color-bg-subtle);
  background-image: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-text-muted) 22%, transparent) 1px,
    transparent 1px
  );
  background-size: 18px 18px;
  overflow-x: auto;
}

.svc-topo__flow {
  display: flex;
  align-items: center;
  gap: 0;
  font-size: var(--text-sm);
  line-height: 1.45;
  min-width: 0;
}

/* Keep single nodes compact and centered even beside a stacked parallel cutover. */
.svc-topo__flow:has(.svc-topo__node--retiring) { align-items: center; }

.svc-topo__group {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: var(--space-3);
  min-width: 10.25rem;
  flex: 1.05 1 12.25rem;
}

.svc-topo__node {
  --stage-accent: var(--color-primary);
  --icon-bg: var(--color-bg-subtle);
  --icon-border: var(--color-border-default);
  --icon-color: var(--color-text-secondary);
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  justify-items: start;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.svc-topo__node:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.svc-topo__flow > .svc-topo__node {
  flex: 0.95 1 9.5rem;
  min-width: 8.25rem;
}

.svc-topo__flow > .svc-topo__node--entry-public {
  flex: 1 1 9.5rem;
  min-width: 8.75rem;
}

.svc-topo__flow > .svc-topo__node--backend {
  flex: 1.35 1 13.75rem;
  min-width: 11rem;
}

/* Stage-specific restrained neutral instrumentation accents.
   Keep specificity at (0,2,0) so trailing [data-state="danger|warning|info"]
   rules always win over stage/protocol accents on abnormal nodes. */
.svc-topo__node[data-proto="https"] {
  --stage-accent: var(--color-proto-https-text);
  --icon-bg: var(--color-proto-https-bg);
  --icon-border: var(--color-proto-https-border);
  --icon-color: var(--color-proto-https-text);
}
.svc-topo__node[data-proto="http"] {
  --stage-accent: var(--color-proto-http-text);
  --icon-bg: var(--color-proto-http-bg);
  --icon-border: var(--color-proto-http-border);
  --icon-color: var(--color-proto-http-text);
}
.svc-topo__node[data-proto="tcp"] {
  --stage-accent: var(--color-proto-tcp-text);
  --icon-bg: var(--color-proto-tcp-bg);
  --icon-border: var(--color-proto-tcp-border);
  --icon-color: var(--color-proto-tcp-text);
}
.svc-topo__node[data-proto="udp"] {
  --stage-accent: var(--color-proto-udp-text);
  --icon-bg: var(--color-proto-udp-bg);
  --icon-border: var(--color-proto-udp-border);
  --icon-color: var(--color-proto-udp-text);
}
.svc-topo__node[data-proto="sni"] {
  --stage-accent: var(--color-proto-sni-text);
  --icon-bg: var(--color-proto-sni-bg);
  --icon-border: var(--color-proto-sni-border);
  --icon-color: var(--color-proto-sni-text);
}
.svc-topo__node[data-proto="proxy"] {
  --stage-accent: var(--color-proto-proxy-text);
  --icon-bg: var(--color-proto-proxy-bg);
  --icon-border: var(--color-proto-proxy-border);
  --icon-color: var(--color-proto-proxy-text);
}

.svc-topo__node[data-stage="relay"] {
  --stage-accent: var(--color-proto-relay-text);
  --icon-bg: var(--color-proto-relay-bg);
  --icon-border: var(--color-proto-relay-border);
  --icon-color: var(--color-proto-relay-text);
}

.svc-topo__node[data-stage="backend"] {
  --stage-accent: var(--color-success-solid);
  --icon-bg: var(--color-bg-subtle);
  --icon-border: var(--color-border-default);
  --icon-color: var(--color-text-secondary);
}

.svc-topo__node[data-state="danger"] {
  --stage-accent: var(--color-danger-solid);
  --icon-bg: var(--color-danger-soft);
  --icon-border: var(--color-danger-border);
  --icon-color: var(--color-danger-text);
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
}

.svc-topo__node[data-state="warning"] {
  --stage-accent: var(--color-warning-solid);
  --icon-bg: var(--color-warning-soft);
  --icon-border: var(--color-warning-border);
  --icon-color: var(--color-warning-text);
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
}

.svc-topo__node[data-state="info"] {
  --stage-accent: var(--color-info-solid);
  --icon-bg: var(--color-info-soft);
  --icon-border: var(--color-info-border);
  --icon-color: var(--color-info-text);
  border-color: var(--color-info-border);
  background: var(--color-bg-surface);
}

.svc-topo__node--retiring {
  border-style: dashed;
  border-color: var(--color-border-strong);
  background: color-mix(in srgb, var(--color-bg-surface) 92%, var(--color-bg-subtle));
}

.svc-topo__head {
  display: flex;
  align-items: center;
  flex-wrap: nowrap;
  gap: var(--space-1-5);
  width: 100%;
  min-width: 0;
}

.svc-topo__icon {
  display: inline-grid;
  place-items: center;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-sm);
  background: var(--icon-bg);
  border: 1px solid var(--icon-border);
  color: var(--icon-color);
  font-size: 0.8125rem;
  flex-shrink: 0;
}

.svc-topo__role,
.svc-topo__note,
.svc-topo__subtle {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-topo__role {
  font-weight: var(--font-semibold);
  line-height: 1.3;
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-topo__proto {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 1.125rem;
  padding: 0 0.3125rem;
  margin-inline-start: auto;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.625rem;
  font-weight: var(--font-medium);
  letter-spacing: 0.015em;
  white-space: nowrap;
  color: var(--color-text-secondary);
}

.svc-topo__proto--info { color: var(--color-text-secondary); }

.svc-topo__proto--primary {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
}

.svc-topo__proto--https {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.svc-topo__proto--http {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}

.svc-topo__proto--tcp {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}

.svc-topo__proto--udp {
  background: var(--color-proto-udp-bg);
  border-color: var(--color-proto-udp-border);
  color: var(--color-proto-udp-text);
}

.svc-topo__proto--sni {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.svc-topo__proto--proxy {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.svc-topo__entry-host {
  max-width: 100%;
  text-wrap: balance;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.svc-topo__cert,
.svc-topo__node-alert,
.svc-topo__inline-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.svc-topo__cert-ok {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.svc-topo__dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
  background: var(--color-text-muted);
}

.svc-topo__dot--success { background: var(--color-success-solid); }
.svc-topo__dot--danger { background: var(--color-danger-solid); }
.svc-topo__dot--neutral { background: var(--color-border-strong); }

.svc-topo__retiring-state {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
}

.svc-topo__label {
  max-width: 100%;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.svc-topo__node-link {
  max-width: 100%;
  text-decoration: none;
}

.svc-topo__node-link:hover,
.svc-topo__node-link:focus-visible {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-topo__backends {
  display: grid;
  gap: var(--space-1-5);
  width: 100%;
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-topo__backend-item {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 2px var(--space-1-5);
  min-width: 0;
}

.svc-topo__backend {
  min-width: 0;
  text-wrap: balance;
  line-height: 1.5;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.svc-topo__backend-item[data-health="unhealthy"] .svc-topo__backend {
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
}

.svc-topo__backend-flag {
  grid-column: 2;
  min-width: 0;
  font-size: 0.6875rem;
  line-height: 1.35;
  font-weight: var(--font-medium);
  color: var(--color-danger-text);
  overflow-wrap: anywhere;
}

.svc-topo__failures {
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.svc-topo__more,
.svc-topo__inline-action {
  min-height: 1.75rem;
  flex-wrap: wrap;
  gap: var(--space-1);
  display: inline-flex;
  align-items: center;
  border: 0;
  padding: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  cursor: pointer;
}

.svc-topo__more:hover,
.svc-topo__inline-action:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

/* Vector SVG Connectors & non-overlapping Transport/RTT capsule */
.svc-topo__connector {
  position: relative;
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: stretch;
  gap: var(--space-1-5);
  min-width: 8.75rem;
  --edge-color: color-mix(in srgb, var(--color-success-solid) 70%, var(--color-border-strong));
  --flow-color: var(--color-success-solid);
  --edge-secondary: var(--color-border-strong);
}

.svc-topo__connector--short {
  flex: 0 0 1.75rem;
  min-width: 1.5rem;
}

.svc-topo__connector--fork {
  flex: 0 0 2rem;
  min-width: 2rem;
  align-self: stretch;
  gap: 0;
}

.svc-topo__connector--merge {
  position: relative;
  display: grid;
  grid-template-columns: minmax(8.5rem, max-content);
  grid-template-rows: minmax(8.5rem, 1fr);
  min-width: 8.5rem;
  align-self: stretch;
  align-items: stretch;
  justify-items: stretch;
  gap: 0;
}

.svc-topo__connector[data-tone="primary"] {
  --edge-color: var(--color-primary);
  --flow-color: var(--color-primary);
}
.svc-topo__connector[data-tone="warning"] { --edge-color: var(--color-warning-solid); }
.svc-topo__connector[data-tone="danger"] { --edge-color: var(--color-danger-solid); }

.svc-topo__connector-tag {
  position: relative;
  z-index: 2;
  display: flex;
  justify-content: center;
  padding-inline: var(--space-1);
}

/* In dual-branch merge mode, keep the transport/RTT capsule in-flow in grid
   cell 1/1 so long labels expand the connector without overflowing, while
   taking the SVG curves out of intrinsic track sizing so <svg>'s default 300px
   replaced-element width never inflates max-content and clips right stages. */
.svc-topo__connector--merge .svc-topo__connector-tag {
  grid-area: 1 / 1;
  position: relative;
  align-self: start;
  justify-self: center;
  padding: 2px var(--space-1-5) 0;
  pointer-events: auto;
}

.svc-topo__connector--merge .svc-topo__svg-wrap {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  min-height: 0;
}

.svc-topo__connector-pill {
  display: inline-flex;
  flex-wrap: nowrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  padding: 0.1875rem 0.5rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  text-align: center;
  line-height: 1.3;
}

.svc-topo__connector[data-tone="primary"] .svc-topo__connector-pill {
  border-color: var(--color-primary-200);
  background: var(--color-bg-surface);
  color: var(--color-primary);
}

.svc-topo__connector[data-tone="warning"] .svc-topo__connector-pill {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

.svc-topo__connector[data-tone="danger"] .svc-topo__connector-pill {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.svc-topo__connector-icon {
  font-size: 0.75rem;
  flex-shrink: 0;
}

.svc-topo__rtt {
  font-family: var(--font-mono);
  font-weight: var(--font-semibold);
}

.svc-topo__rtt::before {
  content: '· ';
  font-weight: var(--font-normal);
  opacity: 0.65;
}

.svc-topo__rtt[data-tone="ok"] { color: var(--color-success-text); }
.svc-topo__rtt[data-tone="warning"] { color: var(--color-warning-text); }

/* SVG vector edge wrapper (desktop horizontal layout) */
.svc-topo__svg-wrap {
  position: relative;
  display: block;
  width: 100%;
  height: 16px;
}

.svc-topo__connector--fork .svc-topo__svg-wrap,
.svc-topo__connector--merge .svc-topo__svg-wrap {
  height: 100%;
  min-height: 8.5rem;
}

.svc-topo__edge-svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.svc-topo__svg-track {
  fill: none;
  stroke: color-mix(in srgb, var(--edge-color) 42%, transparent);
  stroke-width: 1.75;
  stroke-linecap: round;
}

.svc-topo__svg-flow {
  fill: none;
  stroke: var(--flow-color);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-dasharray: 5 9;
  animation: svc-topo-svg-dash 1.6s linear infinite;
}

.svc-topo__connector[data-tone="warning"] .svc-topo__svg-track,
.svc-topo__connector[data-tone="danger"] .svc-topo__svg-track {
  stroke: var(--edge-color);
  stroke-dasharray: 5 4;
}

.svc-topo__connector[data-tone="warning"] .svc-topo__svg-flow,
.svc-topo__connector[data-tone="danger"] .svc-topo__svg-flow {
  display: none;
}

.svc-topo__svg-branch-secondary {
  fill: none;
  stroke: var(--edge-secondary);
  stroke-width: 1.5;
  stroke-dasharray: 4 4;
  stroke-linecap: round;
}

/* Non-distorting vector chevron tips positioned at exact branch endpoints */
.svc-topo__arrow-tip {
  position: absolute;
  right: 2px;
  width: 0.4rem;
  height: 0.4rem;
  border: solid var(--edge-color);
  border-width: 1.75px 1.75px 0 0;
  transform: translateY(-50%) rotate(45deg);
  pointer-events: none;
}

.svc-topo__arrow-tip--mid { top: 50%; }
.svc-topo__arrow-tip--top { top: 23.75%; }
.svc-topo__arrow-tip--bottom { top: 76.25%; }
.svc-topo__arrow-tip--secondary { border-color: var(--edge-secondary); }

/* Fallback hairline connector (shown on narrow vertical & compact modes) */
.svc-topo__line {
  display: none;
  position: relative;
  height: 2px;
  border-radius: var(--radius-full);
  background: color-mix(in srgb, var(--edge-color) 48%, transparent);
}

.svc-topo__connector:not([data-tone="warning"], [data-tone="danger"]) .svc-topo__line::before {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: linear-gradient(90deg, transparent 0%, var(--flow-color) 50%, transparent 100%);
  background-size: 42% 100%;
  background-repeat: no-repeat;
  animation: svc-topo-flow-x 2.4s linear infinite;
}

@keyframes svc-topo-svg-dash {
  from { stroke-dashoffset: 28; }
  to { stroke-dashoffset: 0; }
}

@keyframes svc-topo-flow-x {
  from { background-position: -45% 0; }
  to { background-position: 145% 0; }
}

@keyframes svc-topo-flow-y {
  from { background-position: 0 -45%; }
  to { background-position: 0 145%; }
}

.svc-topo__connector[data-tone="warning"] .svc-topo__line,
.svc-topo__connector[data-tone="danger"] .svc-topo__line {
  background: repeating-linear-gradient(90deg, var(--edge-color) 0 4px, transparent 4px 7px);
}

.svc-topo__line::after {
  content: '';
  position: absolute;
  top: 50%;
  right: 0;
  width: 0.42rem;
  height: 0.42rem;
  border: solid var(--edge-color);
  border-width: 1.75px 1.75px 0 0;
  transform: translateY(-50%) rotate(45deg);
}

/* Vertical stacked pipeline on narrow containers (tablets/phones) */
@container topology (max-width: 56rem) {
  .svc-topo:not(.svc-topo--compact) {
    padding: var(--space-3);
  }
  .svc-topo__flow,
  .svc-topo__flow:has(.svc-topo__node--retiring) {
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-1-5);
  }
  .svc-topo__flow > .svc-topo__group,
  .svc-topo__flow > .svc-topo__node {
    flex: none;
    min-width: 0;
    max-width: none;
  }
  .svc-topo__svg-wrap { display: none; }
  .svc-topo__connector,
  .svc-topo__connector--short,
  .svc-topo__connector--fork,
  .svc-topo__connector--merge {
    display: flex;
    flex: none;
    align-self: stretch;
    flex-direction: row;
    align-items: center;
    justify-content: flex-start;
    gap: var(--space-2-5);
    min-width: 0;
    padding-inline-start: var(--space-4);
  }
  .svc-topo__connector--merge .svc-topo__connector-tag {
    position: static;
    grid-area: auto;
    align-self: auto;
    justify-self: auto;
    padding: 0;
  }
  .svc-topo__connector-tag {
    order: 2;
    justify-content: flex-start;
    padding-inline: 0;
  }
  .svc-topo__line {
    display: block;
    order: 1;
    width: 2px;
    height: 1.375rem;
    flex-shrink: 0;
  }
  .svc-topo__connector:not([data-tone="warning"], [data-tone="danger"]) .svc-topo__line::before {
    background: linear-gradient(180deg, transparent 0%, var(--flow-color) 50%, transparent 100%);
    background-size: 100% 42%;
    animation: svc-topo-flow-y 2.4s linear infinite;
  }
  .svc-topo__connector[data-tone="warning"] .svc-topo__line,
  .svc-topo__connector[data-tone="danger"] .svc-topo__line {
    background: repeating-linear-gradient(180deg, var(--edge-color) 0 4px, transparent 4px 7px);
  }
  .svc-topo__line::after {
    top: auto;
    right: 50%;
    bottom: 0;
    transform: translateX(50%) rotate(135deg);
  }
}

/* Compact mode (used inside Quick Inspect Drawer/Panel): vertical,
   hairline-clean, zero nested boxes inside overlays. */
.svc-topo--compact .svc-topo__flow,
.svc-topo--compact .svc-topo__flow:has(.svc-topo__node--retiring) {
  flex-direction: column;
  align-items: stretch;
  gap: 0;
}

.svc-topo--compact .svc-topo__group,
.svc-topo--compact .svc-topo__node {
  flex: none;
  min-width: 0;
  max-width: none;
}

.svc-topo--compact .svc-topo__node,
.svc-topo--compact .svc-topo__node[data-state] {
  padding: var(--space-2) 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

.svc-topo--compact .svc-topo__line::before,
.svc-topo--compact .svc-topo__svg-wrap {
  display: none;
}

.svc-topo--compact .svc-topo__icon,
.svc-topo--compact .svc-topo__node[data-state] .svc-topo__icon {
  background: transparent;
  border: 0;
  width: 1.125rem;
  height: 1.125rem;
}

.svc-topo--compact .svc-topo__connector,
.svc-topo--compact .svc-topo__connector--short,
.svc-topo--compact .svc-topo__connector--fork,
.svc-topo--compact .svc-topo__connector--merge {
  display: flex;
  flex: none;
  align-self: stretch;
  flex-direction: row;
  align-items: center;
  justify-content: flex-start;
  gap: var(--space-2);
  min-width: 0;
  padding-inline-start: 0.5rem;
}

.svc-topo--compact .svc-topo__connector--merge .svc-topo__connector-tag {
  position: static;
  grid-area: auto;
  align-self: auto;
  justify-self: auto;
  padding: 0;
}

.svc-topo--compact .svc-topo__connector-tag {
  order: 2;
  padding-inline: 0;
}

.svc-topo--compact .svc-topo__connector .svc-topo__connector-pill,
.svc-topo--compact .svc-topo__connector[data-tone] .svc-topo__connector-pill {
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  font-size: var(--text-xs);
}

.svc-topo--compact .svc-topo__line {
  display: block;
  order: 1;
  width: 1.5px;
  height: 1.125rem;
  flex-shrink: 0;
}

.svc-topo--compact .svc-topo__connector[data-tone="warning"] .svc-topo__line,
.svc-topo--compact .svc-topo__connector[data-tone="danger"] .svc-topo__line {
  background: repeating-linear-gradient(180deg, var(--edge-color) 0 4px, transparent 4px 7px);
}

.svc-topo--compact .svc-topo__line::after {
  top: auto;
  right: 50%;
  bottom: 0;
  transform: translateX(50%) rotate(135deg);
}

@media (prefers-reduced-motion: reduce) {
  .svc-topo__svg-flow {
    animation: none;
    display: none;
  }
  .svc-topo__connector:not([data-tone="warning"], [data-tone="danger"]) .svc-topo__line::before {
    animation: none;
    display: none;
  }
}
</style>
