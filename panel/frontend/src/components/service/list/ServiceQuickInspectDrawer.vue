<template>
  <DefineInspectorBody>
    <SkeletonList v-if="!resolvedService && serviceQuery.isFetching.value" :rows="4" />

    <div v-else-if="resolvedService" class="quick-inspect" data-testid="quick-inspect-body">
      <BaseCallout
        v-if="serviceQuery.isError.value"
        tone="warning"
        compact
        data-testid="quick-inspect-error"
      >
        {{ t('serviceCenter.quickInspect.loadFailed') }}
      </BaseCallout>

      <!-- 1. Diagnostic conclusion & quick controls -->
      <section class="quick-inspect__section" data-testid="quick-inspect-status">
        <div class="quick-inspect__section-head">
          <h4 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.statusTitle') }}</h4>
          <span v-if="serviceQuery.isFetching.value" class="quick-inspect__syncing" role="status">
            {{ t('serviceCenter.quickInspect.syncingDetails') }}
          </span>
        </div>

        <div class="quick-inspect__guidance" :data-tone="guidance.tone">
          <div class="quick-inspect__guidance-head">
            <span class="quick-inspect__guidance-icon" aria-hidden="true">
              <span :class="guidanceIcon"></span>
            </span>
            <strong class="quick-inspect__guidance-title" :data-tone="guidance.tone">{{ guidance.title }}</strong>
          </div>
          <p class="quick-inspect__guidance-text">{{ guidance.text }}</p>
        </div>

        <div class="quick-inspect__controls">
          <label v-if="resolvedService.status !== 'deleting'" class="quick-inspect__switch-wrap">
            <BaseSwitch
              :model-value="resolvedService.enabled === true"
              size="sm"
              :disabled="toggling"
              :aria-label="t('serviceCenter.actions.toggleEnabled', { name: drawerTitle })"
              data-testid="quick-inspect-toggle"
              @update:model-value="$emit('toggle-enabled', resolvedService, $event)"
            />
            <span>{{ resolvedService.enabled === true ? t('serviceCenter.detail.enabledLabel') : t('serviceCenter.detail.disabledLabel') }}</span>
          </label>

          <div class="quick-inspect__action-btns">
            <BaseButton
              v-if="canDiagnose"
              variant="secondary"
              size="sm"
              data-testid="quick-inspect-diagnose"
              @click="handleDiagnose"
            >
              {{ t('serviceCenter.actions.runDiagnostics') }}
            </BaseButton>
            <BaseButton
              v-if="resolvedService.status !== 'deleting'"
              variant="secondary"
              size="sm"
              data-testid="quick-inspect-edit"
              @click="handleEdit"
            >
              {{ t('serviceCenter.actions.edit') }}
            </BaseButton>
            <BaseButton
              variant="secondary"
              size="sm"
              data-testid="quick-inspect-logs"
              @click="handleOpenLogs"
            >
              {{ t('serviceCenter.links.viewAccessLogs') }}
            </BaseButton>
            <BaseButton
              v-if="canRetry"
              variant="secondary"
              size="sm"
              :loading="retrying"
              data-testid="quick-inspect-retry"
              @click="$emit('retry', resolvedService)"
            >
              {{ t('serviceCenter.actions.retry') }}
            </BaseButton>
          </div>
        </div>
      </section>

      <!-- 2. Public access address -->
      <section class="quick-inspect__section" data-testid="quick-inspect-access">
        <h4 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.accessTitle') }}</h4>
        <div class="quick-inspect__access-row">
          <span
            v-if="protocol.label"
            class="quick-inspect__proto"
            :class="`quick-inspect__proto--${protocol.proto}`"
            :data-proto="protocol.proto"
          >{{ protocol.label }}</span>
          <CopyField
            v-if="access.copy"
            :value="access.copy"
            :label="t('serviceCenter.fields.entryAddress')"
            inline
            mono
            data-testid="quick-inspect-copy"
          />
          <span v-else class="quick-inspect__mono">{{ access.display || t('serviceCenter.common.noAddress') }}</span>
          <a
            v-if="openHref"
            class="quick-inspect__open-link"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="quick-inspect-open-url"
          >
            {{ t('serviceCenter.actions.open') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
      </section>

      <!-- 3. Live link summary & compact forwarding topology -->
      <section class="quick-inspect__section" data-testid="quick-inspect-topology">
        <h4 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.pathTitle') }}</h4>

        <dl v-if="liveSummaryRows.length" class="quick-inspect__live" data-testid="quick-inspect-live-summary">
          <div v-for="row in liveSummaryRows" :key="row.key" class="quick-inspect__live-row">
            <dt>{{ row.label }}</dt>
            <dd>
              <span
                v-if="row.dot"
                class="quick-inspect__dot"
                :class="`quick-inspect__dot--${row.dot}`"
                aria-hidden="true"
              ></span>
              <span
                :class="[
                  row.mono ? 'quick-inspect__mono' : null,
                  row.tone ? `quick-inspect__tone--${row.tone}` : null
                ]"
              >{{ row.value }}</span>
            </dd>
          </div>
        </dl>

        <ServiceTopologyDiagram
          :service="resolvedService"
          :agents="resolvedAgents"
          compact
        />
      </section>

      <!-- 4. Core attributes key-value table -->
      <section class="quick-inspect__section" data-testid="quick-inspect-meta">
        <h4 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.metaTitle') }}</h4>
        <dl class="quick-inspect__facts">
          <div>
            <dt>{{ t('serviceCenter.fields.id') }}</dt>
            <dd class="quick-inspect__mono">#{{ resolvedService.id }}</dd>
          </div>
          <div v-if="resolvedService.revision">
            <dt>{{ t('serviceCenter.fields.revision') }}</dt>
            <dd class="quick-inspect__mono">r{{ resolvedService.revision }}</dd>
          </div>
          <div v-if="trafficStatsEnabled">
            <dt>{{ t('serviceCenter.fields.cycleTraffic') }}</dt>
            <dd>
              <button
                v-if="traffic"
                type="button"
                class="quick-inspect__link-btn"
                data-testid="quick-inspect-traffic"
                @click="handleOpenTraffic"
              >
                {{ formatBytes(traffic.usedBytes) }}
              </button>
              <span v-else class="quick-inspect__muted">{{ t('serviceCenter.traffic.noData') }}</span>
            </dd>
          </div>
          <div v-if="resolvedService.updated_at">
            <dt>{{ t('serviceCenter.fields.updatedAt') }}</dt>
            <dd>{{ formatServiceTimestamp(resolvedService.updated_at, locale) }}</dd>
          </div>
          <div v-if="tags.length">
            <dt>{{ t('serviceCenter.fields.tags') }}</dt>
            <dd class="quick-inspect__tags">
              <span v-for="tag in tags" :key="tag" class="quick-inspect__tag">#{{ tag }}</span>
            </dd>
          </div>
        </dl>
      </section>
    </div>
  </DefineInspectorBody>

  <DefineInspectorFooter>
    <BaseButton
      variant="ghost"
      size="sm"
      data-testid="quick-inspect-close"
      @click="$emit('update:modelValue', false)"
    >
      {{ t('common.close') }}
    </BaseButton>
    <BaseButton
      v-if="resolvedService"
      variant="primary"
      size="sm"
      data-testid="quick-inspect-open-detail"
      @click="handleOpenDetail"
    >
      {{ t('serviceCenter.actions.openFullDetail') }}
    </BaseButton>
  </DefineInspectorFooter>

  <!-- Desktop wide viewports: docked non-blocking contextual inspector panel -->
  <aside
    v-if="docked && modelValue"
    class="quick-inspect-dock"
    role="complementary"
    :aria-label="drawerTitle"
    data-test="service-quick-inspect-drawer"
    data-testid="service-quick-inspect-drawer"
  >
    <header class="quick-inspect-dock__header">
      <div class="quick-inspect-dock__heading">
        <h3 class="quick-inspect-dock__title" :title="drawerTitle">{{ drawerTitle }}</h3>
        <p v-if="drawerSubtitle" class="quick-inspect-dock__subtitle" :title="drawerSubtitle">{{ drawerSubtitle }}</p>
      </div>
      <div class="quick-inspect-dock__header-actions">
        <ServiceStatusBadge v-if="resolvedService" :service="resolvedService" size="sm" />
        <button
          type="button"
          class="quick-inspect-dock__close"
          :aria-label="t('common.close')"
          @click="$emit('update:modelValue', false)"
        >
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </div>
    </header>

    <div class="quick-inspect-dock__body">
      <ReuseInspectorBody />
    </div>

    <footer class="quick-inspect-dock__footer">
      <ReuseInspectorFooter />
    </footer>
  </aside>

  <!-- Narrow & mobile viewports: slide-over / bottom-sheet drawer -->
  <BaseDrawer
    v-else-if="!docked"
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    data-test="service-quick-inspect-drawer"
    data-testid="service-quick-inspect-drawer"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <template v-if="resolvedService" #header-extra>
      <ServiceStatusBadge :service="resolvedService" size="sm" />
    </template>

    <ReuseInspectorBody />

    <template #footer>
      <ReuseInspectorFooter />
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, onBeforeUnmount, watch } from 'vue'
import { BaseButton, BaseCallout, BaseDrawer, BaseSwitch, CopyField, SkeletonList } from '../../base'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import ServiceTopologyDiagram from '../detail/ServiceTopologyDiagram.vue'
import {
  findAgentName,
  formatServiceTimestamp,
  isHttpsWebService,
  safeHttpHref,
  serviceBackendEntries,
  serviceCanDiagnose,
  serviceCanRetry,
  serviceCertificateDisplay,
  serviceClientAddress,
  serviceCycleTraffic,
  serviceDisplayName,
  serviceGuidance,
  serviceKindLabel,
  servicePathInfo,
  serviceProtocolBadge,
  serviceTransportInfo
} from './servicePresenter.js'
import { nodeStateLabel, nodeSyncState } from '../detail/serviceHealth.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../serviceAgents.js'
import { hasOpenModal } from '../../../composables/useModalStack.js'
import { useService } from '../../../hooks/useServices.js'
import { formatBytes } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'

function createTemplatePair() {
  let renderFn = null
  const Define = (_, { slots }) => {
    renderFn = slots.default
    return null
  }
  const Reuse = () => (typeof renderFn === 'function' ? renderFn() : null)
  return [Define, Reuse]
}

const [DefineInspectorBody, ReuseInspectorBody] = createTemplatePair()
const [DefineInspectorFooter, ReuseInspectorFooter] = createTemplatePair()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  docked: { type: Boolean, default: false },
  serviceId: { type: [String, Number], default: '' },
  initialService: { type: Object, default: null },
  agents: { type: Array, default: () => [] },
  trafficStatsEnabled: { type: Boolean, default: true },
  toggling: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits([
  'update:modelValue',
  'open-detail',
  'open-traffic',
  'open-logs',
  'edit',
  'diagnose',
  'retry',
  'toggle-enabled'
])

const { t, locale } = useI18n()

function onDockedKeydown(event) {
  if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing) return
  if (hasOpenModal()) return
  emit('update:modelValue', false)
}

watch(
  () => props.docked && props.modelValue,
  (active) => {
    if (typeof window === 'undefined') return
    if (active) window.addEventListener('keydown', onDockedKeydown)
    else window.removeEventListener('keydown', onDockedKeydown)
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onDockedKeydown)
})

const activeId = computed(() => String(props.serviceId || props.initialService?.id || '').trim())
const serviceQuery = useService(activeId, {
  enabled: computed(() => props.modelValue && Boolean(activeId.value))
})

const matchingInitialService = computed(() => (
  props.initialService && String(props.initialService.id) === activeId.value
    ? props.initialService
    : null
))

const resolvedService = computed(() => {
  const fetched = serviceQuery.data?.value
  const initial = matchingInitialService.value
  if (fetched && String(fetched.id) === activeId.value) {
    if (fetched.traffic == null && initial?.traffic != null) {
      return { ...fetched, traffic: initial.traffic }
    }
    return fetched
  }
  return initial || fetched || null
})

const nodeLookup = useAgentLookup(
  computed(() => [resolvedService.value?.entry_agent_id, resolvedService.value?.service_agent_id]),
  { enabled: computed(() => props.modelValue && Boolean(resolvedService.value)) }
)

const resolvedAgents = computed(() => mergeAgentLists(
  props.agents,
  agentsFromServices(resolvedService.value),
  nodeLookup.agents.value
))

const drawerTitle = computed(() => (
  resolvedService.value
    ? serviceDisplayName(resolvedService.value, t)
    : t('serviceCenter.quickInspect.title')
))

const protocol = computed(() => (
  resolvedService.value
    ? serviceProtocolBadge(resolvedService.value, t)
    : { label: '', tone: 'neutral', mode: '', proto: 'web' }
))

const drawerSubtitle = computed(() => {
  if (!resolvedService.value) return ''
  const proto = protocol.value.label
  const kind = serviceKindLabel(resolvedService.value, t)
  return [kind, proto && proto !== kind ? proto : '', `#${resolvedService.value.id}`].filter(Boolean).join(' · ')
})

const guidance = computed(() => (
  resolvedService.value
    ? serviceGuidance(resolvedService.value, t, locale.value)
    : { key: 'unknown', tone: 'info', title: '', text: '' }
))

const guidanceIcon = computed(() => {
  if (guidance.value.tone === 'success') return 'i-ph-check-circle-fill'
  if (guidance.value.tone === 'danger') return 'i-ph-warning-octagon-fill'
  if (guidance.value.tone === 'warning') return 'i-ph-warning-circle-fill'
  return 'i-ph-info-fill'
})

const access = computed(() => (
  resolvedService.value
    ? serviceClientAddress(resolvedService.value, resolvedAgents.value, t)
    : { display: '', copy: '' }
))

const openHref = computed(() => (
  resolvedService.value?.kind === 'web'
    ? safeHttpHref(resolvedService.value?.entry?.frontend_url)
    : ''
))

const liveSummaryRows = computed(() => {
  const svc = resolvedService.value
  if (!svc) return []
  const rows = []

  if (isHttpsWebService(svc)) {
    const cert = serviceCertificateDisplay(svc, t)
    if (cert.applicable && cert.label) {
      const dot = cert.tone === 'danger' ? 'danger' : cert.tone === 'warning' ? 'warning' : cert.state === 'ready' ? 'success' : 'info'
      rows.push({
        key: 'cert',
        label: t('serviceCenter.fields.certificate'),
        value: cert.label,
        dot,
        tone: cert.tone === 'danger' || cert.tone === 'warning' ? cert.tone : ''
      })
    }
  }

  const entryId = String(svc.entry_agent_id || '').trim()
  if (entryId) {
    const entryNode = (Array.isArray(svc.nodes) ? svc.nodes : []).find((n) => n.agent_id === entryId) || null
    const entryName = entryNode?.name || findAgentName(entryId, resolvedAgents.value) || entryId
    const sync = entryNode ? nodeSyncState(entryNode) : 'unknown'
    const dot = sync === 'applied' ? 'success' : ['failed', 'offline', 'missing'].includes(sync) ? 'danger' : sync === 'blocked' ? 'warning' : 'info'
    const stateSuffix = entryNode && sync !== 'applied' ? ` · ${nodeStateLabel(entryNode, t)}` : ''
    rows.push({
      key: 'entry',
      label: t('serviceCenter.fields.entryNode'),
      value: `${entryName}${stateSuffix}`,
      dot,
      tone: dot === 'danger' || dot === 'warning' ? dot : ''
    })
  }

  const path = servicePathInfo(svc, t)
  const transport = serviceTransportInfo(svc, t)
  const modeLabel = transport.label || path.label
  if (modeLabel) {
    const rttText = transport.rttMs ? ` · ${transport.rttMs} ms` : ''
    const highRtt = Boolean(transport.rttMs && transport.rttMs >= 150)
    rows.push({
      key: 'path',
      label: t('serviceCenter.fields.path'),
      value: `${modeLabel}${rttText}`,
      mono: Boolean(transport.rttMs),
      tone: highRtt ? 'warning' : ''
    })
  }

  const backends = serviceBackendEntries(svc, t)
  if (backends.length) {
    const unhealthy = backends.filter((b) => b.state === 'unhealthy').length
    const healthy = backends.filter((b) => b.state === 'healthy').length
    const unknown = backends.length - healthy - unhealthy
    let summaryText = ''
    let dot = 'neutral'
    let tone = ''
    if (unhealthy > 0 || healthy > 0) {
      const parts = []
      if (healthy > 0) parts.push(t('serviceCenter.guide.healthyCount', { count: healthy }))
      if (unhealthy > 0) parts.push(t('serviceCenter.guide.failedCount', { count: unhealthy }))
      if (unknown > 0) parts.push(t('serviceCenter.guide.unknownCount', { count: unknown }))
      summaryText = parts.join(' / ')
      dot = unhealthy > 0 ? 'danger' : 'success'
      tone = unhealthy > 0 ? 'danger' : ''
    } else {
      summaryText = backends.length === 1
        ? backends[0].label
        : t('serviceCenter.common.multipleBackends', { first: backends[0].label, count: backends.length })
    }
    rows.push({
      key: 'backends',
      label: t('serviceCenter.fields.backends'),
      value: summaryText,
      dot,
      tone,
      mono: unhealthy === 0 && healthy === 0
    })
  }

  return rows
})

const traffic = computed(() => (
  serviceCycleTraffic(resolvedService.value || {})
  || serviceCycleTraffic(matchingInitialService.value || {})
))
const canDiagnose = computed(() => serviceCanDiagnose(resolvedService.value))
const canRetry = computed(() => serviceCanRetry(resolvedService.value))
const tags = computed(() => (
  Array.isArray(resolvedService.value?.tags) ? resolvedService.value.tags.filter(Boolean) : []
))

function handleEdit() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('edit', target)
}

function handleDiagnose() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('diagnose', target)
}

function handleOpenLogs() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-logs', target)
}

function handleOpenDetail() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-detail', target)
}

function handleOpenTraffic() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-traffic', target)
}
</script>

<style scoped>
/* Docked desktop contextual inspector card */
.quick-inspect-dock {
  position: sticky;
  top: var(--space-2);
  display: flex;
  flex-direction: column;
  max-height: calc(100dvh - var(--header-height, 56px) - 2.5rem);
  min-width: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
  box-sizing: border-box;
}

.quick-inspect-dock__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2-5);
  padding: var(--space-3-5) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  flex-shrink: 0;
}

.quick-inspect-dock__heading {
  min-width: 0;
  flex: 1 1 auto;
}

.quick-inspect-dock__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: var(--tracking-tight);
  line-height: 1.3;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-inspect-dock__subtitle {
  margin: 2px 0 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-inspect-dock__header-actions {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-shrink: 0;
}

.quick-inspect-dock__close {
  display: inline-grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  font-size: 1rem;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.quick-inspect-dock__close:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.quick-inspect-dock__close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.quick-inspect-dock__body {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: var(--space-4);
  overscroll-behavior: contain;
}

.quick-inspect-dock__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  flex-shrink: 0;
}

/* Shared inspector body styles */
.quick-inspect {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0;
  min-width: 0;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}

.quick-inspect__section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2-5);
  padding-block: var(--space-3-5);
  min-width: 0;
}

.quick-inspect__section:first-child {
  padding-top: 0;
}

.quick-inspect__section:last-child {
  padding-bottom: 0;
}

.quick-inspect__section + .quick-inspect__section {
  border-top: 1px solid var(--color-border-subtle);
}

.quick-inspect__section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.quick-inspect__heading {
  margin: 0;
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--color-text-tertiary);
}

.quick-inspect__syncing,
.quick-inspect__muted {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.quick-inspect__guidance {
  --qi-accent: var(--color-info-solid);
  --qi-bg: var(--color-info-50);
  --qi-border: var(--color-info-border);
  --qi-icon-color: var(--color-info-text);
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--qi-border);
  border-left: 3px solid var(--qi-accent);
  background: var(--qi-bg);
}

/* Healthy state stays quiet neutral instrumentation surface (no pastel wash) */
.quick-inspect__guidance[data-tone="success"] {
  --qi-accent: var(--color-success-solid);
  --qi-bg: var(--color-bg-subtle);
  --qi-border: var(--color-border-default);
  --qi-icon-color: var(--color-success-solid);
}

.quick-inspect__guidance[data-tone="warning"] {
  --qi-accent: var(--color-warning-solid);
  --qi-bg: var(--color-warning-50);
  --qi-border: var(--color-warning-border);
  --qi-icon-color: var(--color-warning-text);
}

.quick-inspect__guidance[data-tone="danger"] {
  --qi-accent: var(--color-danger-solid);
  --qi-bg: var(--color-danger-50);
  --qi-border: var(--color-danger-border);
  --qi-icon-color: var(--color-danger-text);
}

.quick-inspect__guidance-head {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.quick-inspect__guidance-icon {
  display: inline-grid;
  place-items: center;
  width: 1.25rem;
  height: 1.25rem;
  border-radius: var(--radius-xs);
  color: var(--qi-icon-color);
  font-size: 0.9375rem;
  flex-shrink: 0;
}

.quick-inspect__guidance-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.quick-inspect__guidance-title[data-tone="danger"] { color: var(--color-danger-text); }
.quick-inspect__guidance-title[data-tone="warning"] { color: var(--color-warning-text); }
.quick-inspect__guidance-title[data-tone="success"] { color: var(--color-text-primary); }

.quick-inspect__guidance-text {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.quick-inspect__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.quick-inspect__switch-wrap {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.quick-inspect__action-btns {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.quick-inspect__access-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.quick-inspect__proto {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 1.125rem;
  padding: 0 0.375rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1;
}

.quick-inspect__proto--https {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}
.quick-inspect__proto--http {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}
.quick-inspect__proto--tcp {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}
.quick-inspect__proto--udp {
  background: var(--color-proto-udp-bg);
  border-color: var(--color-proto-udp-border);
  color: var(--color-proto-udp-text);
}
.quick-inspect__proto--sni {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}
.quick-inspect__proto--proxy {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.quick-inspect__open-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.quick-inspect__open-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

/* Live link summary key-value rows */
.quick-inspect__live {
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.quick-inspect__live-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  font-size: var(--text-xs);
  min-width: 0;
}

.quick-inspect__live-row dt {
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.quick-inspect__live-row dd {
  margin: 0;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  text-align: right;
  overflow-wrap: anywhere;
}

.quick-inspect__dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
  background: var(--color-text-muted);
}

.quick-inspect__dot--success { background: var(--color-success-solid); }
.quick-inspect__dot--warning { background: var(--color-warning-solid); }
.quick-inspect__dot--danger { background: var(--color-danger-solid); }
.quick-inspect__dot--info { background: var(--color-info-solid); }
.quick-inspect__dot--neutral { background: var(--color-border-strong); }

.quick-inspect__tone--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }
.quick-inspect__tone--warning { color: var(--color-warning-text); font-weight: var(--font-semibold); }

.quick-inspect__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.quick-inspect__facts {
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
}

.quick-inspect__facts > div {
  display: grid;
  grid-template-columns: 6.5rem minmax(0, 1fr);
  gap: var(--space-2-5);
  align-items: baseline;
  font-size: var(--text-xs);
}

.quick-inspect__facts dt {
  color: var(--color-text-tertiary);
}

.quick-inspect__facts dd {
  margin: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.quick-inspect__link-btn {
  border: 0;
  padding: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-family: var(--font-mono);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
}

.quick-inspect__link-btn:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.quick-inspect__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.quick-inspect__tag {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-1-5);
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
}
</style>
