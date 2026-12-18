<template>
  <div class="svc-overview" data-testid="service-overview-tab">
    <!-- One issue at a time, by priority; the rest fold into "N more". -->
    <div v-if="issues.length" class="svc-overview__issues">
      <template v-for="(issue, index) in issues" :key="issue">
        <template v-if="index === 0 || showAllIssues">
          <!-- Blocked / needs upgrade -->
          <BaseCallout
            v-if="issue === 'upgrade'"
            tone="warning"
            :title="t('serviceCenter.needsUpgrade.bannerTitle')"
            data-testid="overview-needs-upgrade-banner"
          >
            <p class="svc-overview__callout-body">
              {{ t('serviceCenter.needsUpgrade.bannerBody', { nodes: upgradeNodeNames }) }}
            </p>
            <template #actions>
              <BaseButton variant="secondary" size="sm" :to="upgradeGuideRoute" data-testid="overview-upgrade-link">
                {{ t('serviceCenter.needsUpgrade.viewGuide') }}
              </BaseButton>
            </template>
          </BaseCallout>

          <!-- Deleting -->
          <BaseCallout
            v-else-if="issue === 'deleting'"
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

          <!-- Entry cutover -->
          <BaseCallout
            v-else-if="issue === 'cutover'"
            :tone="service.cutover.last_error ? 'danger' : 'info'"
            :title="cutoverTitle"
            data-testid="overview-cutover-banner"
          >
            <p class="svc-overview__cutover-line">
              <span>{{ findAgentName(service.cutover.from_agent_id, agents) || '—' }}</span>
              <BaseBadge tone="neutral" size="sm">
                {{ service.cutover.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
              </BaseBadge>
              <span class="svc-overview__arrow" aria-hidden="true">→</span>
              <span>{{ findAgentName(service.cutover.to_agent_id, agents) || '—' }}</span>
              <BaseBadge :tone="service.cutover.new_entry_ready ? 'success' : 'primary'" size="sm">
                {{ service.cutover.new_entry_ready ? t('serviceCenter.cutover.newReady') : t('serviceCenter.cutover.newPreparing') }}
              </BaseBadge>
            </p>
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

          <!-- Failure / degraded with actionable troubleshooting -->
          <BaseCallout
            v-else-if="issue === 'failure'"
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
              <BaseButton
                v-if="troubleshootingGuide?.action"
                variant="ghost"
                size="sm"
                :to="troubleshootingGuide.action.to"
              >
                {{ troubleshootingGuide.action.label }}
              </BaseButton>
              <BaseButton variant="ghost" size="sm" data-testid="overview-open-diagnostics" @click="$emit('open-tab', 'diagnostics')">
                {{ t('serviceCenter.actions.runDiagnostics') }}
              </BaseButton>
            </template>
          </BaseCallout>
        </template>
      </template>

      <button
        v-if="issues.length > 1"
        type="button"
        class="svc-overview__more-issues"
        :aria-expanded="showAllIssues ? 'true' : 'false'"
        data-testid="overview-more-issues"
        @click="showAllIssues = !showAllIssues"
      >
        {{ showAllIssues ? t('serviceCenter.overview.fewerIssues') : t('serviceCenter.overview.moreIssues', { count: issues.length - 1 }) }}
      </button>
    </div>

    <div class="svc-overview__grid">
      <!-- Access: can it be reached, and how to check -->
      <SectionCard
        :title="t('serviceCenter.overview.accessTitle')"
        heading-tag="h3"
        class="svc-overview__access"
        data-testid="overview-access-card"
      >
        <template v-if="openHref" #actions>
          <BaseButton
            variant="primary"
            size="sm"
            :href="openHref"
            target="_blank"
            data-testid="overview-open-entry"
          >
            {{ t('serviceCenter.actions.openEntry') }}
          </BaseButton>
        </template>

        <CopyField
          :value="entryAddress"
          :label="t('serviceCenter.fields.entryAddress')"
          mono
          data-testid="overview-entry-copy"
        />

        <div v-if="reachability" class="svc-overview__reach" data-testid="overview-reachability">
          <span class="svc-overview__label">{{ t('serviceCenter.overview.reachabilityLabel') }}</span>
          <BaseBadge :tone="reachability.tone" size="sm">{{ reachability.label }}</BaseBadge>
          <BaseBadge v-if="reachability.stale" tone="warning" size="sm">{{ t('serviceCenter.checks.stale') }}</BaseBadge>
          <span v-if="reachability.checkedAt" class="svc-overview__muted">{{ formatServiceTimestamp(reachability.checkedAt, locale) }}</span>
        </div>

        <div v-if="verifyCommand" class="svc-overview__verify">
          <button
            type="button"
            class="svc-overview__disclosure"
            :aria-expanded="verifyOpen ? 'true' : 'false'"
            :aria-controls="verifyPanelId"
            data-testid="overview-verify-toggle"
            @click="verifyOpen = !verifyOpen"
          >
            <span class="svc-overview__disclosure-icon i-ph-caret-right" :class="{ 'svc-overview__disclosure-icon--open': verifyOpen }" aria-hidden="true"></span>
            {{ t('serviceCenter.overview.howToVerify') }}
          </button>
          <div v-show="verifyOpen" :id="verifyPanelId" class="svc-overview__verify-body">
            <CopyField
              :value="verifyCommand"
              :label="t('serviceCenter.overview.verifyCommandLabel')"
              mono
              data-testid="overview-verify-command"
            />
            <p class="svc-overview__hint">{{ t('serviceCenter.overview.externalVerifyHint') }}</p>
          </div>
        </div>
      </SectionCard>

      <!-- Key information -->
      <SectionCard
        :title="t('serviceCenter.overview.summaryTitle')"
        heading-tag="h3"
        class="svc-overview__info"
        data-testid="overview-summary-card"
      >
        <dl class="svc-overview__facts">
          <div v-for="item in summaryItems" :key="item.key" class="svc-overview__fact">
            <dt>{{ item.label }}</dt>
            <dd :class="{ 'svc-overview__mono': item.mono }" :title="item.value">{{ item.value }}</dd>
          </div>
        </dl>
        <div class="svc-overview__links">
          <BaseButton
            variant="ghost"
            size="sm"
            :to="{ path: '/logs', query: { service_id: String(service.id) } }"
            data-testid="overview-logs-link"
          >
            <span class="i-ph-list-magnifying-glass" aria-hidden="true"></span>
            {{ t('serviceCenter.links.viewAccessLogs') }}
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            :to="{ path: '/notifications', query: { service_id: String(service.id) } }"
            data-testid="overview-alerts-link"
          >
            <span class="i-ph-bell" aria-hidden="true"></span>
            {{ t('serviceCenter.links.viewAlerts') }}
          </BaseButton>
        </div>
      </SectionCard>
    </div>

    <!-- Path: entry → service side → backend -->
    <ServiceTopologyDiagram :service="service" :agents="agents" />

    <!-- Recent traffic (provided by the page; hidden when traffic stats are off) -->
    <slot name="traffic" />
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, CopyField, SectionCard } from '../../base'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { serviceReachability } from './serviceHealth.js'
import { useI18n } from '../../../i18n'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import {
  findAgentName,
  formatServiceTimestamp,
  safeHttpHref,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateInfo,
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
  cancellingCutover: { type: Boolean, default: false }
})

defineEmits(['retry', 'complete-cutover', 'cancel-cutover', 'open-tab'])

const { locale, t } = useI18n()

const verifyOpen = ref(false)
const verifyPanelId = `svc-overview-verify-${useId()}`
const showAllIssues = ref(false)

const entryAddress = computed(() => serviceEntrySummary(props.service))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const verifyCommand = computed(() => serviceConnectivityCommand(props.service, props.agents))
const reachability = computed(() => serviceReachability(props.service, t))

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

// Priority: needs upgrade, deleting, cutover, failure.
const issues = computed(() => {
  const list = []
  if (needsUpgrade.value) list.push('upgrade')
  if (props.service?.status === 'deleting') list.push('deleting')
  if (props.service?.cutover && props.service?.status !== 'deleting') list.push('cutover')
  if (showFailureBanner.value) list.push('failure')
  return list
})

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

const pathInfo = computed(() => servicePathInfo(props.service, t))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))

const nodesText = computed(() => {
  const entry = findAgentName(props.service?.entry_agent_id, props.agents) || '—'
  const sid = props.service?.service_agent_id
  if (!sid || sid === props.service?.entry_agent_id) return entry
  return `${entry} → ${findAgentName(sid, props.agents)}`
})

const summaryItems = computed(() => {
  const items = [
    { key: 'backends', label: t('serviceCenter.fields.backends'), value: serviceBackendsSummary(props.service, t), mono: true },
    { key: 'path', label: t('serviceCenter.fields.path'), value: pathInfo.value.label },
    { key: 'nodes', label: t('serviceCenter.fields.nodes'), value: nodesText.value }
  ]
  if (certInfo.value.applicable) {
    items.push({ key: 'cert', label: t('serviceCenter.fields.certificate'), value: certInfo.value.label })
  }
  items.push(
    { key: 'kind', label: t('serviceCenter.fields.kind'), value: serviceKindLabel(props.service, t) },
    { key: 'tags', label: t('serviceCenter.fields.tags'), value: props.service.tags?.length ? props.service.tags.map((tag) => `#${tag}`).join(' ') : '—' },
    { key: 'updated', label: t('serviceCenter.fields.updatedAt'), value: formatServiceTimestamp(props.service.updated_at, locale.value), mono: true }
  )
  return items
})

function resourceKindLabel(kind) {
  const key = `serviceCenter.resourceKinds.${kind}`
  const translated = t(key)
  return translated === key ? t('serviceCenter.resourceKinds.resource') : translated
}
</script>

<style scoped>
.svc-overview {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-overview__issues {
  display: grid;
  gap: var(--space-2);
}

.svc-overview__more-issues {
  justify-self: start;
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.svc-overview__more-issues:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-overview__more-issues:focus-visible,
.svc-overview__disclosure:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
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

.svc-overview__cutover-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0 0 var(--space-1-5);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.svc-overview__arrow {
  color: var(--color-text-tertiary);
}

.svc-overview__guide {
  margin-top: var(--space-2);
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

.svc-overview__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--space-4);
  align-items: start;
  min-width: 0;
}

.svc-overview__reach {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-overview__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-overview__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-overview__verify {
  display: grid;
  gap: var(--space-2);
}

.svc-overview__disclosure {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  justify-self: start;
  padding: var(--space-1) var(--space-1-5);
  margin-left: calc(var(--space-1-5) * -1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-overview__disclosure:hover {
  color: var(--color-text-primary);
}

.svc-overview__disclosure-icon {
  width: 0.875rem;
  height: 0.875rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-overview__disclosure-icon--open {
  transform: rotate(90deg);
}

.svc-overview__verify-body {
  display: grid;
  gap: var(--space-1-5);
}

.svc-overview__hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.svc-overview__facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}

.svc-overview__fact {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-overview__fact dt {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-overview__fact dd {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.svc-overview__links {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-left: calc(var(--space-2) * -1);
}

.svc-overview__links span {
  width: 0.875rem;
  height: 0.875rem;
}

.svc-overview__error-line {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
  overflow-wrap: anywhere;
}

.svc-overview__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

@media (max-width: 960px) {
  .svc-overview__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 420px) {
  .svc-overview__facts {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
