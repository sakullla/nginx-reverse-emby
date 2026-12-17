<template>
  <div class="svc-overview" data-testid="service-overview-tab">
    <!-- Blocked / Needs Upgrade Banner (R13) -->
    <BaseCallout
      v-if="needsUpgrade"
      tone="warning"
      :title="t('serviceCenter.needsUpgrade.bannerTitle')"
      data-testid="overview-needs-upgrade-banner"
    >
      <p class="svc-overview__callout-body">
        {{ t('serviceCenter.needsUpgrade.bannerBody', { nodes: upgradeNodeNames }) }}
      </p>
      <template #actions>
        <RouterLink class="btn btn--secondary btn--sm" :to="upgradeGuideRoute" data-testid="overview-upgrade-link">
          {{ t('serviceCenter.needsUpgrade.viewGuide') }}
        </RouterLink>
      </template>
    </BaseCallout>

    <!-- Deleting Progress Banner (R9) -->
    <BaseCallout
      v-if="service.status === 'deleting'"
      tone="warning"
      :title="t('serviceCenter.deleting.bannerTitle')"
      data-testid="overview-deleting-banner"
    >
      <p class="svc-overview__callout-body">{{ t('serviceCenter.deleting.bannerBody') }}</p>
      <ul v-if="service.deletion?.retained?.length" class="svc-overview__bullet-list">
        <li v-for="(item, idx) in service.deletion.retained" :key="idx">
          <strong>{{ resourceKindLabel(item.kind) }}</strong>
          <span v-if="item.id"> ({{ item.id }})</span>: {{ item.reason }}
        </li>
      </ul>
      <template #actions>
        <BaseButton
          variant="secondary"
          size="sm"
          :loading="retrying"
          data-testid="overview-deleting-retry"
          @click="$emit('retry')"
        >
          {{ t('serviceCenter.actions.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <!-- Cutover Progress Banner (R8) -->
    <BaseCallout
      v-if="service.cutover && service.status !== 'deleting'"
      :tone="service.cutover.last_error ? 'danger' : 'info'"
      :title="cutoverTitle"
      data-testid="overview-cutover-banner"
    >
      <div class="svc-overview__cutover-grid">
        <div>
          <span class="svc-overview__muted">{{ t('serviceCenter.cutover.fromNode') }}:</span>
          <strong> {{ findAgentName(service.cutover.from_agent_id, agents) || '—' }}</strong>
          <BaseBadge tone="neutral" size="sm" class="svc-overview__inline-badge">
            {{ service.cutover.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
          </BaseBadge>
        </div>
        <div>
          <span class="svc-overview__muted">{{ t('serviceCenter.cutover.toNode') }}:</span>
          <strong> {{ findAgentName(service.cutover.to_agent_id, agents) || '—' }}</strong>
          <BaseBadge :tone="service.cutover.new_entry_ready ? 'success' : 'primary'" size="sm" class="svc-overview__inline-badge">
            {{ service.cutover.new_entry_ready ? t('serviceCenter.cutover.newReady') : t('serviceCenter.cutover.newPreparing') }}
          </BaseBadge>
        </div>
      </div>
      <p v-if="service.cutover.last_error" class="svc-overview__error-line">
        {{ service.cutover.last_error }}
      </p>
      <p v-else class="svc-overview__callout-body">
        {{ isParallelCutover ? t('serviceCenter.cutover.parallelHelp') : t('serviceCenter.cutover.replaceHelp') }}
      </p>
      <template #actions>
        <template v-if="isParallelCutover">
          <BaseButton
            variant="primary"
            size="sm"
            :loading="completingCutover"
            :disabled="cancellingCutover"
            data-testid="cutover-complete-btn"
            @click="$emit('complete-cutover')"
          >
            {{ t('serviceCenter.cutover.completeBtn') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="cancellingCutover"
            :disabled="completingCutover"
            data-testid="cutover-cancel-btn"
            @click="$emit('cancel-cutover')"
          >
            {{ t('serviceCenter.cutover.cancelBtn') }}
          </BaseButton>
        </template>
        <BaseButton
          v-else-if="service.cutover.last_error"
          variant="secondary"
          size="sm"
          :loading="retrying"
          data-testid="cutover-retry-btn"
          @click="$emit('retry')"
        >
          {{ t('serviceCenter.actions.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <!-- Failure / Degraded Banner with Actionable Troubleshooting (R7, R17) -->
    <BaseCallout
      v-if="showFailureBanner"
      :tone="service.status === 'failed' ? 'danger' : 'warning'"
      :title="failureBannerTitle"
      data-testid="overview-status-banner"
    >
      <p v-if="service.status_reason" class="svc-overview__callout-body">{{ service.status_reason }}</p>
      <div v-if="troubleshootingGuide" class="svc-overview__guide" data-testid="overview-troubleshooting-guide">
        <div class="svc-overview__guide-title">{{ troubleshootingGuide.title }}</div>
        <ol class="svc-overview__guide-steps">
          <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
        </ol>
      </div>
      <template #actions>
        <BaseButton
          v-if="canRetry"
          variant="secondary"
          size="sm"
          :loading="retrying"
          data-testid="overview-retry-btn"
          @click="$emit('retry')"
        >
          {{ t('serviceCenter.actions.retry') }}
        </BaseButton>
        <RouterLink
          v-if="troubleshootingGuide?.action"
          class="btn btn--ghost btn--sm"
          :to="troubleshootingGuide.action.to"
        >
          {{ troubleshootingGuide.action.label }}
        </RouterLink>
      </template>
    </BaseCallout>

    <!-- Access Entry + Client Verification (R7) -->
    <div class="svc-overview__top-grid">
      <section class="svc-overview__card" data-testid="overview-access-card">
        <div class="svc-overview__card-head">
          <h4 class="svc-overview__card-title">{{ t('serviceCenter.overview.accessTitle') }}</h4>
          <a
            v-if="openHref"
            class="btn btn--primary btn--sm"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="overview-open-entry"
          >
            {{ t('serviceCenter.actions.openEntry') }}
          </a>
        </div>

        <CopyField
          :value="entryAddress"
          :label="t('serviceCenter.fields.entryAddress')"
          mono
          data-testid="overview-entry-copy"
        />

        <div v-if="verifyCommand" class="svc-overview__verify">
          <span class="svc-overview__label">{{ t('serviceCenter.overview.verifyCommandLabel') }}</span>
          <CopyField
            :value="verifyCommand"
            :label="t('serviceCenter.overview.verifyCommandLabel')"
            mono
            data-testid="overview-verify-command"
          />
          <p class="svc-overview__hint">{{ t('serviceCenter.overview.externalVerifyHint') }}</p>
        </div>
      </section>

      <!-- Client Confirmation (R7: explicitly separated from system probes) -->
      <section class="svc-overview__card" data-testid="overview-client-check-card">
        <div class="svc-overview__card-head">
          <h4 class="svc-overview__card-title">{{ t('serviceCenter.clientCheck.title') }}</h4>
          <BaseBadge :tone="clientCheckTone" size="sm" data-testid="client-check-badge">
            {{ clientCheckStatusLabel }}
          </BaseBadge>
        </div>

        <p class="svc-overview__hint">{{ t('serviceCenter.clientCheck.description') }}</p>

        <div v-if="clientCheck?.confirmed_at" class="svc-overview__meta-line">
          <span>{{ t('serviceCenter.clientCheck.checkedAt') }}:</span>
          <span class="svc-overview__mono">{{ formatServiceTimestamp(clientCheck.confirmed_at, locale) }}</span>
          <BaseBadge v-if="clientCheck.stale" tone="warning" size="sm" data-testid="client-check-stale">
            {{ t('serviceCenter.checks.stale') }}
          </BaseBadge>
        </div>

        <div class="svc-overview__card-actions">
          <BaseButton
            v-if="!clientCheck?.confirmed || clientCheck?.stale"
            variant="secondary"
            size="sm"
            :loading="patchingClientCheck"
            data-testid="client-check-confirm-btn"
            @click="$emit('update-client-check', { confirmed: true })"
          >
            {{ t('serviceCenter.clientCheck.markConfirmed') }}
          </BaseButton>
          <BaseButton
            v-else
            variant="ghost"
            size="sm"
            :loading="patchingClientCheck"
            data-testid="client-check-reset-btn"
            @click="$emit('update-client-check', { confirmed: false })"
          >
            {{ t('serviceCenter.clientCheck.markUnconfirmed') }}
          </BaseButton>
        </div>
      </section>
    </div>

    <!-- Topology Diagram -->
    <ServiceTopologyDiagram :service="service" :agents="agents" />

    <!-- Nodes Apply Status + System Checks (R7) -->
    <div class="svc-overview__checks-grid">
      <section class="svc-overview__card" data-testid="overview-nodes-card">
        <div class="svc-overview__card-head">
          <h4 class="svc-overview__card-title">{{ t('serviceCenter.overview.nodesTitle') }}</h4>
          <span class="svc-overview__muted">{{ t('serviceCenter.overview.revisionLabel', { rev: service.revision || 1 }) }}</span>
        </div>

        <div v-if="nodes.length" class="svc-overview__list">
          <div
            v-for="node in nodes"
            :key="node.agent_id"
            class="svc-overview__row"
            :data-testid="`overview-node-${node.agent_id}`"
          >
            <div class="svc-overview__row-main">
              <RouterLink class="svc-overview__node-link" :to="`/agents/${encodeURIComponent(node.agent_id)}`">
                {{ node.name || findAgentName(node.agent_id, agents) }}
              </RouterLink>
              <div class="svc-overview__role-tags">
                <BaseBadge v-for="role in node.roles" :key="role" tone="neutral" size="sm">
                  {{ roleLabel(role) }}
                </BaseBadge>
              </div>
              <span v-if="node.message" class="svc-overview__error-line">{{ node.message }}</span>
            </div>
            <div class="svc-overview__row-right">
              <span class="svc-overview__mono svc-overview__rev">
                r{{ node.applied_revision ?? 0 }} / r{{ node.required_revision ?? 0 }}
              </span>
              <StatusPill :status="nodePillStatus(node)" :label="nodeStateLabel(node)" size="sm" />
            </div>
          </div>
        </div>
        <p v-else class="svc-overview__hint">{{ t('serviceCenter.overview.noNodes') }}</p>
      </section>

      <section class="svc-overview__card" data-testid="overview-checks-card">
        <div class="svc-overview__card-head">
          <h4 class="svc-overview__card-title">{{ t('serviceCenter.checks.title') }}</h4>
          <BaseButton variant="ghost" size="sm" data-testid="overview-open-diagnostics" @click="$emit('open-tab', 'diagnostics')">
            {{ t('serviceCenter.actions.runDiagnostics') }}
          </BaseButton>
        </div>

        <div v-if="checks.length" class="svc-overview__list">
          <div
            v-for="(check, index) in checks"
            :key="`${check.kind}-${check.agent_id || ''}-${index}`"
            class="svc-overview__row"
            :class="{ 'svc-overview__row--stale': check.stale }"
            :data-testid="`overview-check-${check.kind}`"
          >
            <div class="svc-overview__row-main">
              <div class="svc-overview__check-top">
                <strong class="svc-overview__check-kind">{{ checkKindLabel(check.kind) }}</strong>
                <BaseBadge :tone="serviceCheckTone(check)" size="sm">{{ checkStatusLabel(check) }}</BaseBadge>
                <BaseBadge v-if="check.stale" tone="warning" size="sm" data-testid="check-stale-badge">
                  {{ t('serviceCenter.checks.stale') }}
                </BaseBadge>
              </div>
              <div class="svc-overview__check-meta">
                <span v-if="check.agent_id">{{ t('serviceCenter.checks.location') }}: {{ findAgentName(check.agent_id, agents) }}</span>
                <code v-if="check.target" class="svc-overview__mono">{{ check.target }}</code>
              </div>
              <p v-if="check.message" class="svc-overview__check-msg">{{ check.message }}</p>
              <span v-if="check.checked_at" class="svc-overview__check-time">
                {{ formatServiceTimestamp(check.checked_at, locale) }}
              </span>
            </div>
          </div>
        </div>
        <p v-else class="svc-overview__hint">{{ t('serviceCenter.checks.empty') }}</p>
      </section>
    </div>

    <!-- Summary Key-Value + Quick Links to Logs & Alerts (R10) -->
    <section class="svc-overview__card" data-testid="overview-summary-card">
      <div class="svc-overview__card-head">
        <h4 class="svc-overview__card-title">{{ t('serviceCenter.overview.summaryTitle') }}</h4>
        <div class="svc-overview__quick-links">
          <RouterLink
            class="btn btn--secondary btn--sm"
            :to="{ path: '/logs', query: { service_id: String(service.id) } }"
            data-testid="overview-logs-link"
          >
            {{ t('serviceCenter.links.viewAccessLogs') }}
          </RouterLink>
          <RouterLink
            class="btn btn--secondary btn--sm"
            :to="{ path: '/notifications', query: { service_id: String(service.id) } }"
            data-testid="overview-alerts-link"
          >
            {{ t('serviceCenter.links.viewAlerts') }}
          </RouterLink>
        </div>
      </div>

      <BaseKeyValue :items="summaryItems" :columns="3" />
    </section>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, BaseCallout, BaseKeyValue, CopyField, StatusPill } from '../../base'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { useI18n } from '../../../i18n'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import {
  findAgentName,
  formatServiceTimestamp,
  safeHttpHref,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceCheckTone,
  serviceConnectivityCommand,
  serviceEntrySummary,
  serviceHasNeedsUpgrade,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  servicePathInfo
} from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  retrying: { type: Boolean, default: false },
  completingCutover: { type: Boolean, default: false },
  cancellingCutover: { type: Boolean, default: false },
  patchingClientCheck: { type: Boolean, default: false }
})

defineEmits(['retry', 'complete-cutover', 'cancel-cutover', 'update-client-check', 'open-tab'])

const { locale, t } = useI18n()

const entryAddress = computed(() => serviceEntrySummary(props.service))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const verifyCommand = computed(() => serviceConnectivityCommand(props.service, props.agents))

const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const upgradeNodes = computed(() => serviceNeedsUpgradeNodes(props.service))
const upgradeNodeNames = computed(() => (
  upgradeNodes.value.map((n) => n.name || findAgentName(n.agent_id, props.agents)).join(', ') || findAgentName(props.service?.entry_agent_id, props.agents)
))
const upgradeGuideRoute = computed(() => {
  const targetId = upgradeNodes.value[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? `/agents/${encodeURIComponent(targetId)}` : '/agents'
})

const isParallelCutover = computed(() => props.service?.cutover?.mode === 'parallel')
const cutoverTitle = computed(() => (
  isParallelCutover.value
    ? t('serviceCenter.cutover.parallelTitle')
    : t('serviceCenter.cutover.replaceTitle')
))

const canRetry = computed(() => serviceCanRetry(props.service))

const showFailureBanner = computed(() => (
  !needsUpgrade.value
  && props.service?.status !== 'deleting'
  && ['failed', 'degraded'].includes(props.service?.status)
))

const failureBannerTitle = computed(() => (
  props.service?.status === 'failed'
    ? t('serviceCenter.overview.failedTitle')
    : t('serviceCenter.overview.degradedTitle')
))

const troubleshootingGuide = computed(() => {
  if (!showFailureBanner.value) return null
  return getTroubleshootingGuide({
    status_reason: props.service?.status_reason,
    error: props.service?.certificate?.last_error || props.service?.cutover?.last_error
  }, { t, locale: locale.value })
})

const clientCheck = computed(() => props.service?.client_check || props.service?.state?.client_check || null)
const clientCheckTone = computed(() => {
  if (clientCheck.value?.stale) return 'warning'
  if (!clientCheck.value?.confirmed) return 'neutral'
  return 'success'
})
const clientCheckStatusLabel = computed(() => {
  if (clientCheck.value?.stale) return t('serviceCenter.clientCheck.stale')
  if (!clientCheck.value?.confirmed) return t('serviceCenter.clientCheck.unconfirmed')
  return t('serviceCenter.clientCheck.confirmed')
})

const nodes = computed(() => (Array.isArray(props.service?.nodes) ? props.service.nodes : []))
const checks = computed(() => (Array.isArray(props.service?.checks) ? props.service.checks : []))

const pathInfo = computed(() => servicePathInfo(props.service, t))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))

const summaryItems = computed(() => {
  const items = [
    { key: 'id', label: t('serviceCenter.fields.id'), value: `#${props.service.id}`, mono: true },
    { key: 'kind', label: t('serviceCenter.fields.kind'), value: serviceKindLabel(props.service, t) },
    { key: 'path', label: t('serviceCenter.fields.path'), value: pathInfo.value.summary || pathInfo.value.label },
    { key: 'backends', label: t('serviceCenter.fields.backends'), value: serviceBackendsSummary(props.service, t), mono: true }
  ]
  if (certInfo.value.applicable) {
    items.push({ key: 'cert', label: t('serviceCenter.fields.certificate'), value: certInfo.value.label })
  }
  items.push(
    { key: 'tags', label: t('serviceCenter.fields.tags'), value: props.service.tags?.length ? props.service.tags.join(', ') : '—' },
    { key: 'updated', label: t('serviceCenter.fields.updatedAt'), value: formatServiceTimestamp(props.service.updated_at, locale.value), mono: true }
  )
  return items
})

function resourceKindLabel(kind) {
  const key = `serviceCenter.resourceKinds.${kind}`
  const translated = t(key)
  return translated === key ? t('serviceCenter.resourceKinds.resource') : translated
}

function roleLabel(role) {
  const key = `serviceCenter.nodeRoles.${role}`
  const translated = t(key)
  return translated === key ? role : translated
}

function nodePillStatus(node) {
  if (node.state === 'applied') return 'active'
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return 'blocked'
  if (node.state === 'offline') return 'offline'
  if (node.state === 'failed') return 'failed'
  return 'pending'
}

function nodeStateLabel(node) {
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return t('serviceCenter.nodeState.needsUpgrade')
  const key = `serviceCenter.nodeState.${node.state}`
  const translated = t(key)
  return translated === key ? node.state : translated
}

function checkKindLabel(kind) {
  const key = `serviceCenter.checks.kinds.${kind}`
  const translated = t(key)
  return translated === key ? kind : translated
}

function checkStatusLabel(check) {
  const code = Number(check?.http_status_code)
  if (check?.status === 'http_status' && Number.isInteger(code) && code > 0) {
    return `HTTP ${code}`
  }
  const key = `serviceCenter.checks.states.${check?.status}`
  const translated = t(key)
  return translated === key ? (check?.status || '—') : translated
}
</script>

<style scoped>
.svc-overview {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-overview__callout-body {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.5;
}

.svc-overview__bullet-list {
  margin: var(--space-2) 0 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  display: grid;
  gap: var(--space-1);
}

.svc-overview__cutover-grid {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  margin-bottom: var(--space-2);
  font-size: var(--text-xs);
}

.svc-overview__inline-badge {
  margin-left: var(--space-1);
}

.svc-overview__guide {
  margin-top: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
}

.svc-overview__guide-title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin-bottom: var(--space-1);
}

.svc-overview__guide-steps {
  margin: 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  display: grid;
  gap: 2px;
}

.svc-overview__top-grid,
.svc-overview__checks-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
  min-width: 0;
}

.svc-overview__card {
  display: grid;
  gap: var(--space-3);
  align-content: start;
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  min-width: 0;
}

.svc-overview__card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-overview__card-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-overview__verify {
  display: grid;
  gap: var(--space-1-5);
}

.svc-overview__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-overview__hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.svc-overview__muted {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-overview__meta-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.svc-overview__card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-overview__list {
  display: grid;
  gap: var(--space-2);
}

.svc-overview__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-overview__row--stale {
  border-style: dashed;
  border-color: color-mix(in srgb, var(--color-warning) 50%, var(--color-border-subtle));
}

.svc-overview__row-main {
  display: grid;
  gap: 4px;
  min-width: 0;
  flex: 1;
}

.svc-overview__row-right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.svc-overview__node-link {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.svc-overview__node-link:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.svc-overview__role-tags,
.svc-overview__check-top,
.svc-overview__check-meta,
.svc-overview__quick-links {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-overview__check-kind {
  font-size: var(--text-xs);
  color: var(--color-text-primary);
}

.svc-overview__check-meta,
.svc-overview__check-time {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.svc-overview__check-msg {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.svc-overview__error-line {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger);
  overflow-wrap: anywhere;
}

.svc-overview__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-overview__rev {
  color: var(--color-text-tertiary);
}

@media (max-width: 860px) {
  .svc-overview__top-grid,
  .svc-overview__checks-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 520px) {
  .svc-overview__row {
    flex-direction: column;
  }

  .svc-overview__row-right {
    width: 100%;
    justify-content: space-between;
  }
}
</style>
