<template>
  <SectionCard class="svc-health" data-testid="service-health-panel">
    <!-- Layer 1: Node config sync (rN/rN) & system checks -->
    <WorkbenchSection
      flat
      ref="syncSection"
      section-id="sync-checks"
      data-test="diagnostics-sync-section"
      data-testid="diagnostics-sync-section"
      :model-value="syncOpen"
      :title="t('serviceCenter.diagnostics.syncSectionTitle')"
      :has-error="hasSyncAlert"
      :error-text="syncAlertText"
      @update:model-value="handleSyncToggle"
    >
      <template #summary>
        {{ syncSummary }}
        <span v-if="pendingCount" data-testid="sync-pending-count"> · {{ t('serviceCenter.diagnostics.syncPending', { count: pendingCount }) }}</span>
      </template>

      <div class="svc-health__blocks">
        <!-- Node apply progress (clean primary view; revision numbers live in Technical Details) -->
        <section class="svc-health__block" data-testid="overview-nodes-card">
          <h4 class="svc-health__block-title">{{ t('serviceCenter.overview.nodesTitle') }}</h4>

          <ul v-if="nodes.length" class="svc-health__list">
            <li
              v-for="node in nodes"
              :key="node.agent_id"
              class="svc-health__row"
              :data-testid="`overview-node-${node.agent_id}`"
            >
              <div class="svc-health__row-main">
                <div class="svc-health__row-title">
                  <RouterLink class="svc-health__link" :to="serviceAgentRoute(service, node.agent_id, timeContext)">
                    {{ node.name || findAgentName(node.agent_id, agents) }}
                  </RouterLink>
                  <span v-if="node.roles?.length" class="svc-health__muted">{{ node.roles.map(roleLabel).join(' · ') }}</span>
                </div>
                <span v-if="nodeSyncState(node) !== 'applied' && node.required_revision" class="svc-health__muted" data-testid="node-current-revision">
                  {{ revisions(node) }}
                </span>
                <span v-if="nodeListenErrorText(node)" class="svc-health__error">{{ nodeListenErrorText(node) }}</span>
                <span v-else-if="node.message" class="svc-health__error">{{ safeChangeText(node.message) }}</span>
              </div>
              <div class="svc-health__row-side">
                <StatusPill :status="nodePillStatus(node)" :label="nodeStateLabel(node)" size="sm" />
              </div>
            </li>
          </ul>
          <p v-else class="svc-health__muted">{{ t('serviceCenter.overview.noNodes') }}</p>
        </section>

        <!-- System checks (raw probe tokens like "reachable" hidden from main view) -->
        <section class="svc-health__block" data-testid="overview-checks-card">
          <h4 class="svc-health__block-title">{{ t('serviceCenter.checks.title') }}</h4>

          <ul v-if="checks.length" class="svc-health__list">
            <li
              v-for="(check, index) in checks"
              :key="`${check.kind}-${check.agent_id || ''}-${index}`"
              class="svc-health__row"
              :class="{ 'svc-health__row--stale': check.stale }"
              :data-testid="`overview-check-${check.kind}`"
            >
              <div class="svc-health__row-main">
                <div class="svc-health__row-title">
                  <strong class="svc-health__check-kind">{{ checkKindLabel(check.kind) }}</strong>
                  <span v-if="check.stale" class="svc-health__status" data-tone="warning" data-testid="check-stale-badge">
                    <StatusMark tone="warning" />
                    {{ t('serviceCenter.checks.stale') }}
                  </span>
                </div>
                <div class="svc-health__meta">
                  <span v-if="check.agent_id">{{ findAgentName(check.agent_id, agents) }}</span>
                  <code v-if="check.target && !isRawRevisionTarget(check.target) && (check.kind !== 'certificate_issuance' || check.certificate_id)" class="svc-health__mono">{{ safeChangeText(check.target) }}</code>
                  <span v-if="check.checked_at && !String(check.checked_at).startsWith('0001-')">{{ formatServiceTimestamp(check.checked_at, locale) }}</span>
                </div>
                <RouterLink
                  v-if="check.kind === 'certificate_issuance' && check.certificate_id && !check.stale"
                  class="svc-health__link"
                  :to="serviceCertificateRoute({ ...service, certificate: check }, timeContext)"
                  data-testid="diagnostic-issuance"
                >{{ t('serviceCenter.actions.fixCertificate') }} #{{ check.certificate_id }}</RouterLink>
                <p v-if="visibleCheckMessage(check) && (check.kind !== 'certificate_issuance' || check.certificate_id)" class="svc-health__message">{{ visibleCheckMessage(check) }}</p>
              </div>
              <div class="svc-health__row-side">
                <span class="svc-health__status" :data-tone="check.stale ? 'neutral' : serviceCheckTone(check)"><StatusMark :tone="check.stale ? 'neutral' : serviceCheckTone(check)" />{{ checkStatusLabel(check) }}</span>
              </div>
            </li>
          </ul>
          <p v-else class="svc-health__muted">{{ t('serviceCenter.checks.empty') }}</p>
        </section>

        <!-- Raw configuration, attempts and diagnostic evidence -->
        <details v-if="nodes.length || rawCheckEntries.length" class="svc-health__tech" data-testid="diagnostics-tech-details">
          <summary class="svc-health__tech-summary">
            {{ t('serviceCenter.diagnostics.techDetailsToggle') }}
          </summary>
          <div class="svc-health__tech-body">
            <div class="svc-health__mono svc-health__muted">
              {{ t('serviceCenter.guide.originalStatus', { state: service.status || '—' }) }}
              <template v-if="service.revision"> · {{ t('serviceCenter.overview.revisionLabel', { rev: service.revision }) }}</template>
            </div>
            <ul v-if="nodes.length" class="svc-health__tech-list">
              <li v-for="node in nodes" :key="`tech-${node.agent_id}`" class="svc-health__mono">
                {{ node.name || node.agent_id }} · {{ revisions(node) }} ({{ node.state }})
                <span v-if="node.applied_revision && node.applied_revision !== node.current_revision">
                  · {{ t('serviceCenter.guide.lastAttempt', { revision: node.applied_revision }) }}
                </span>
              </li>
            </ul>
            <ul v-if="rawCheckEntries.length" class="svc-health__tech-list">
              <li v-for="(entry, idx) in rawCheckEntries" :key="`raw-${idx}`" class="svc-health__mono">
                {{ entry }}
              </li>
            </ul>
          </div>
        </details>
      </div>
    </WorkbenchSection>

    <!-- Optional middle layer slot (used by ServiceDetailPage for Related Resources) -->
    <slot name="after-sync" />

    <!-- Layer 3: Client access confirmation (kept apart from node-side probes) -->
    <WorkbenchSection
      flat
      ref="clientSection"
      section-id="client-check"
      data-test="diagnostics-client-check-section"
      data-testid="diagnostics-client-check-section"
      :model-value="clientCheckOpen"
      :title="t(loopback ? 'serviceCenter.guide.loopbackCheck' : 'serviceCenter.diagnostics.clientCheckSectionTitle')"
      @update:model-value="handleClientToggle"
    >
      <template #summary>
        <span class="svc-health__status" :data-tone="clientCheckView.tone" data-testid="client-check-badge">
          <StatusMark :tone="clientCheckView.tone" />
          {{ clientCheckView.label }}
        </span>
      </template>

      <div class="svc-health__client" data-testid="overview-client-check-card">
        <div class="svc-health__client-info">
          <ServiceClientAddress :service="service" :agents="agents" prefix="client-check" />
          <p>{{ t(loopback ? 'serviceCenter.guide.loopbackHint' : 'serviceCenter.clientCheck.description') }}</p>
          <div v-if="clientCheck?.confirmed_at" class="svc-health__meta" :data-testid="clientCheck.stale ? 'client-check-stale' : undefined">
            <span>{{ t('serviceCenter.clientCheck.checkedAt') }}</span>
            <time :datetime="clientCheck.confirmed_at">{{ formatServiceTimestamp(clientCheck.confirmed_at, locale) }}</time>
          </div>
        </div>

        <BaseButton
          v-if="canWrite && (!clientCheck?.confirmed || clientCheck?.stale)"
          variant="secondary"
          size="sm"
          :loading="patchingClientCheck"
          data-testid="client-check-confirm-btn"
          @click="$emit('update-client-check', { confirmed: true })"
        >
          <span class="i-ph-check-circle" aria-hidden="true"></span>
          {{ t('serviceCenter.clientCheck.markConfirmed') }}
        </BaseButton>
        <BaseButton
          v-else-if="canWrite"
          variant="ghost"
          size="sm"
          :loading="patchingClientCheck"
          data-testid="client-check-reset-btn"
          @click="$emit('update-client-check', { confirmed: false })"
        >
          {{ t('serviceCenter.clientCheck.markUnconfirmed') }}
        </BaseButton>
      </div>
    </WorkbenchSection>
  </SectionCard>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseButton, SectionCard, StatusMark, StatusPill, WorkbenchSection } from '../../base'
import ServiceClientAddress from './ServiceClientAddress.vue'
import { isLoopbackEntry } from '../serviceHosts.js'
import { safeChangeText } from '../../../utils/safeChangeText.js'
import { useI18n } from '../../../i18n'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import { formatListenErrorSummary } from '../serviceBackendMessages.js'
import {
  serviceAgentRoute,
  serviceCertificateRoute,
  findAgentName,
  formatServiceTimestamp,
  serviceCheckTone
} from '../list/servicePresenter.js'
import {
  checkKindLabel as kindLabel,
  checkStatusLabel as statusLabel,
  clientCheckState,
  serviceIssues,
  nodeSyncState,
  nodePillStatus,
  nodeStateLabel as stateLabel,
  roleLabel as nodeRoleLabel
} from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  timeContext: { type: Object, default: () => ({}) },
  patchingClientCheck: { type: Boolean, default: false }
})

defineEmits(['update-client-check'])

const { locale, t } = useI18n()
const { canWrite } = useResourceAccess()

const nodes = computed(() => (Array.isArray(props.service?.nodes) ? props.service.nodes : []))
const loopback = computed(() => isLoopbackEntry(props.service))
const clientCheck = computed(() => props.service?.client_check || props.service?.state?.client_check || null)
const allChecks = computed(() => (Array.isArray(props.service?.checks) ? props.service.checks : []))
// A client confirmation belongs in its own section. Retain all messages in technical details.
const checks = computed(() => allChecks.value.filter(check => check.kind !== 'client_check' || !clientCheck.value))

function revisions(node) {
  const current = Number(node.current_revision) > 0 ? 'r' + node.current_revision : t('serviceCenter.status.unknown')
  const target = Number(node.required_revision) > 0 ? 'r' + node.required_revision : '—'
  return t('serviceCenter.guide.currentAndTarget', { current, target })
}

const appliedNodeCount = computed(() => nodes.value.filter(node => nodeSyncState(node) === 'applied').length)

const issues = computed(() => serviceIssues(props.service).filter(item => item.kind !== 'backend_health'))
const pendingCount = computed(() => issues.value.filter(issue => issue.state === 'pending').length)
const syncIssueCount = computed(() => issues.value.length - pendingCount.value)
const hasSyncAlert = computed(() => (
  syncIssueCount.value > 0 || ['failed', 'degraded', 'blocked'].includes(props.service?.status)
))
const expandSync = computed(() => hasSyncAlert.value || pendingCount.value > 0 || Boolean(props.service?.cutover))

const syncSummary = computed(() => {
  if (!nodes.value.length) return t('serviceCenter.overview.noNodes')
  return t('serviceCenter.diagnostics.syncSectionSummary', { applied: appliedNodeCount.value, total: nodes.value.length })
})

function isRawRevisionTarget(target) {
  return /^revision\s+\d+$/i.test(String(target || '').trim())
}

function isRawProbeToken(message) {
  return /^(reachable|ok|connected|ready)$/i.test(String(message || '').trim())
}

function visibleCheckMessage(check) {
  const msg = String(check?.message || '').trim()
  if (!msg || isRawProbeToken(msg) || (check.http_status_code && msg === 'HTTP ' + check.http_status_code)) return ''
  return safeChangeText(msg)
}

const rawCheckEntries = computed(() => allChecks.value
  .filter((check) => (check.kind !== 'certificate_issuance' || check.certificate_id) &&
    (check?.message || isRawRevisionTarget(check?.target)))
  .map((check) => `${check.kind}${check.agent_id ? `@${check.agent_id}` : ''}: ${[check.target, check.message].filter(Boolean).map(safeChangeText).join(' · ')}`))

const syncAlertText = computed(() => {
  if (syncIssueCount.value > 0) {
    return t('serviceCenter.diagnostics.syncSectionAlert', { count: syncIssueCount.value })
  }
  return hasSyncAlert.value ? t('serviceCenter.status.attention') : ''
})

const clientCheckView = computed(() => clientCheckState(clientCheck.value, t))

// "Not verified yet" is told by the summary; only a changed setup opens it.
const clientCheckNeedsAttention = computed(() => Boolean(clientCheck.value?.stale))

const userToggledSync = ref(false)
const syncOpen = ref(expandSync.value)
const userToggledClient = ref(false)
const clientCheckOpen = ref(clientCheckNeedsAttention.value)
const syncSection = ref(null)
const clientSection = ref(null)

async function focusSection(target) {
  const section = target === 'client' ? clientSection : syncSection
  section.value?.expand()
  await nextTick()
  section.value?.focus()
  section.value?.scrollIntoView({ behavior: 'instant', block: 'start' })
}

defineExpose({ focusSection })

function handleSyncToggle(val) {
  userToggledSync.value = true
  syncOpen.value = Boolean(val)
}

function handleClientToggle(val) {
  userToggledClient.value = true
  clientCheckOpen.value = Boolean(val)
}

watch(
  () => props.service?.id,
  () => {
    userToggledSync.value = false
    syncOpen.value = expandSync.value
    userToggledClient.value = false
    clientCheckOpen.value = clientCheckNeedsAttention.value
  }
)

watch(expandSync, (next) => {
  if (!userToggledSync.value) syncOpen.value = next
})

watch(clientCheckNeedsAttention, (next) => {
  if (!userToggledClient.value) clientCheckOpen.value = next
})

const roleLabel = (role) => nodeRoleLabel(role, t)
const nodeStateLabel = (node) => stateLabel(node, t)
const nodeListenErrorText = (node) => formatListenErrorSummary(node?.listen_error, t)
const checkKindLabel = (kind) => kindLabel(kind, t)
const checkStatusLabel = (check) => statusLabel(check, t)
</script>

<style scoped>
.svc-health :deep(.workbench-section) {
  scroll-margin-block-start: calc(var(--detail-tab-height, 0px) + var(--space-3));
}

.svc-health {
  container: service-health / inline-size;
  padding-block: var(--space-1);
  overflow-wrap: break-word;
  word-break: normal;
}
.svc-health :deep(.section-block__body) { gap: 0; }
.svc-health :deep([data-section-id="sync-checks"]) { border-top: 0; }
.svc-health__status {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.svc-health__status[data-tone="warning"] { color: var(--color-warning-text); --tone-bg: var(--color-warning-soft); }
.svc-health__status[data-tone="danger"] { color: var(--color-danger-text); --tone-bg: var(--color-danger-soft); }
.svc-health__status[data-tone="success"] { color: var(--color-success-text); --tone-bg: var(--color-success-soft); }

.svc-health__row-side .svc-health__status {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
  padding: 2px var(--space-1-5);
  border-radius: var(--radius-sm);
  background: var(--tone-bg, var(--color-bg-subtle));
}

.svc-health__blocks {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.svc-health__block {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.svc-health__block + .svc-health__block {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-health__block-title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-health__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-health__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-2-5) 0;
}

.svc-health__row + .svc-health__row {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-health :deep(:is(.workbench-section--flat, .workbench-section--flat .workbench-section__body)) {
  background: transparent;
  box-shadow: none;
}

.svc-health__row--stale .svc-health__check-kind {
  color: var(--color-text-secondary);
}

.svc-health__row-main {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  flex: 1 1 auto;
  gap: var(--space-1);
  min-width: 0;
}

.svc-health__row-title,
.svc-health__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-health__row-side {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.svc-health__link {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.svc-health__link:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.svc-health__check-kind {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.svc-health__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-health__message {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-health__error {
  color: var(--color-danger-text);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-health__muted {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-health__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-health__client {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-health__client-info {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  flex: 1 1 18rem;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
}

.svc-health__client-info p { margin: 0; }
.svc-health__client-info .service-access { color: var(--color-text-primary); }
.svc-health__client :deep(.btn) { white-space: normal; height: auto; }

@container service-health (width >= 50rem) {
  .svc-health__blocks {
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    gap: var(--space-3) var(--space-5);
  }
  .svc-health__block { align-content: start; }
  .svc-health__block + .svc-health__block {
    padding-top: 0;
    padding-inline-start: var(--space-5);
    border-top: 0;
    border-inline-start: 1px solid var(--color-border-subtle);
  }
  .svc-health__tech { grid-column: 1 / -1; }
}

@container service-health (width < 28rem) {
  .svc-health__client :deep(.btn) { width: 100%; }
}


.svc-health__tech {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-health__tech-summary {
  cursor: pointer;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.svc-health__tech-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  margin-top: var(--space-2);
}

.svc-health__tech-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 4px;
  margin: 0;
  padding-left: var(--space-4);
}

@media (max-width: 520px) {
  .svc-health__row { gap: var(--space-2); }
  .svc-health__row-side { max-width: 40%; }
  .svc-health__row-title { gap: var(--space-1); }
}
</style>
