<template>
  <article
    class="svc-card"
    :class="{
      'svc-card--selected': selected,
      'svc-card--disabled': service.enabled === false,
      'svc-card--deleting': service.status === 'deleting',
      'svc-card--attention': hasAttention
    }"
    :data-testid="`service-card-${service.id}`"
  >
    <div class="svc-card__head">
      <div class="svc-card__identity">
        <label v-if="selectable" class="svc-card__check" @click.stop>
          <input
            type="checkbox"
            class="svc-card__checkbox"
            :checked="selected"
            :aria-label="t('ui.table.selectRow', { name: displayName })"
            data-testid="service-card-checkbox"
            @change="$emit('toggle-select', service.id)"
          />
        </label>

        <BaseBadge
          :tone="service.kind === 'web' ? 'primary' : 'neutral'"
          size="sm"
          data-testid="service-kind-badge"
        >
          {{ kindLabel }}
        </BaseBadge>

        <BaseBadge v-if="portModeLabel" tone="neutral" size="sm" mono>
          {{ portModeLabel }}
        </BaseBadge>

        <RouterLink
          class="svc-card__name"
          :to="{ name: 'service-detail', params: { id: String(service.id) } }"
          data-testid="service-card-link"
        >
          {{ displayName }}
        </RouterLink>
      </div>

      <div class="svc-card__head-actions">
        <ServiceStatusBadge :service="service" size="sm" />
        <BaseSwitch
          v-if="service.status !== 'deleting'"
          :model-value="service.enabled === true"
          size="sm"
          :disabled="toggling"
          :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
          data-testid="service-card-toggle"
          @update:model-value="$emit('toggle-enabled', service, $event)"
        />
        <BaseMenu
          :items="menuItems"
          variant="icon"
          :aria-label="t('serviceCenter.actions.more')"
          align="end"
          @select="handleMenuSelect"
        />
      </div>
    </div>

    <div class="svc-card__entry-row">
      <div class="svc-card__entry">
        <CopyField
          :value="entryAddress"
          :label="t('serviceCenter.fields.entryAddress')"
          inline
          mono
          data-testid="service-card-entry"
        />
      </div>
      <a
        v-if="openHref"
        class="svc-card__open-link"
        :href="openHref"
        target="_blank"
        rel="noopener noreferrer"
        :title="t('serviceCenter.actions.openEntry')"
        data-testid="service-card-open"
      >
        {{ t('serviceCenter.actions.open') }}
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
          <polyline points="15 3 21 3 21 9" />
          <line x1="10" y1="14" x2="21" y2="3" />
        </svg>
      </a>
    </div>

    <div class="svc-card__meta">
      <div class="svc-card__meta-item">
        <span class="svc-card__meta-label">{{ t('serviceCenter.fields.entryNode') }}</span>
        <span class="svc-card__meta-value">
          {{ entryAgentLabel }}
          <template v-if="serviceAgentLabel">
            <span class="svc-card__arrow" aria-hidden="true">→</span>
            {{ serviceAgentLabel }}
          </template>
        </span>
      </div>

      <div class="svc-card__meta-item">
        <span class="svc-card__meta-label">{{ t('serviceCenter.fields.path') }}</span>
        <span class="svc-card__meta-value">
          <BaseBadge :tone="pathInfo.tone" size="sm">{{ pathInfo.label }}</BaseBadge>
        </span>
      </div>

      <div class="svc-card__meta-item svc-card__meta-item--wide">
        <span class="svc-card__meta-label">{{ t('serviceCenter.fields.backends') }}</span>
        <span class="svc-card__meta-value svc-card__meta-value--mono" :title="backendsSummary">
          {{ backendsSummary }}
        </span>
      </div>

      <div v-if="certInfo.applicable" class="svc-card__meta-item">
        <span class="svc-card__meta-label">{{ t('serviceCenter.fields.certificate') }}</span>
        <span class="svc-card__meta-value">
          <BaseBadge :tone="certInfo.tone" size="sm" :title="certInfo.detail || undefined">
            {{ certInfo.label }}
          </BaseBadge>
        </span>
      </div>
    </div>

    <div v-if="trafficState && trafficState.state !== 'disabled'" class="svc-card__traffic" data-testid="service-card-traffic">
      <TrafficBar
        v-if="trafficState.state === 'ready' && trafficState.bucket"
        :accounted="trafficState.bucket.accounted_bytes"
        :rx="trafficState.bucket.rx_bytes"
        :tx="trafficState.bucket.tx_bytes"
        :node-total="trafficState.nodeTotal"
        @click="$emit('open-traffic', service)"
      />
      <div v-else class="svc-card__traffic-empty" data-testid="service-card-traffic-nodata">
        <span class="svc-card__meta-label">{{ t('serviceCenter.fields.traffic') }}</span>
        <span class="svc-card__traffic-nodata">{{ t('serviceCenter.traffic.noData') }}</span>
      </div>
    </div>

    <div v-if="noticeText" class="svc-card__notice" :class="`svc-card__notice--${noticeTone}`" data-testid="service-card-notice">
      <span class="svc-card__notice-text">{{ noticeText }}</span>
      <RouterLink
        v-if="needsUpgrade"
        class="svc-card__notice-link"
        :to="upgradeNodeLink"
        data-testid="service-card-upgrade-link"
      >
        {{ t('serviceCenter.needsUpgrade.viewGuide') }}
      </RouterLink>
      <BaseButton
        v-else-if="canRetry && service.status !== 'pending'"
        variant="ghost"
        size="sm"
        data-testid="service-card-retry"
        @click="$emit('retry', service)"
      >
        {{ t('serviceCenter.actions.retry') }}
      </BaseButton>
    </div>

    <div v-if="service.tags?.length" class="svc-card__tags">
      <button
        v-for="tag in service.tags"
        :key="tag"
        type="button"
        class="svc-card__tag"
        :title="t('serviceCenter.filters.filterByTag', { tag })"
        data-testid="service-card-tag"
        @click="$emit('select-tag', tag)"
      >
        #{{ tag }}
      </button>
    </div>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, BaseMenu, BaseSwitch, CopyField } from '../../base'
import TrafficBar from '../../traffic/TrafficBar.vue'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  safeHttpHref,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceDisplayName,
  serviceEntrySummary,
  serviceHasNeedsUpgrade,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  servicePathInfo,
  servicePortModeLabel
} from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  trafficState: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false }
})

const emit = defineEmits([
  'toggle-select',
  'toggle-enabled',
  'edit',
  'diagnose',
  'retry',
  'delete',
  'select-tag',
  'open-traffic'
])

const { t } = useI18n()

const displayName = computed(() => serviceDisplayName(props.service, t))
const kindLabel = computed(() => serviceKindLabel(props.service, t))
const portModeLabel = computed(() => servicePortModeLabel(props.service, t))
const entryAddress = computed(() => serviceEntrySummary(props.service))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const entryAgentLabel = computed(() => findAgentName(props.service?.entry_agent_id, props.agents) || '—')
const serviceAgentLabel = computed(() => {
  const sid = props.service?.service_agent_id
  if (!sid || sid === props.service?.entry_agent_id) return ''
  return findAgentName(sid, props.agents)
})
const pathInfo = computed(() => servicePathInfo(props.service, t))
const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const canRetry = computed(() => serviceCanRetry(props.service))
const hasAttention = computed(() => ['failed', 'degraded', 'blocked'].includes(props.service?.status) || needsUpgrade.value)

const upgradeNodeLink = computed(() => {
  const nodes = serviceNeedsUpgradeNodes(props.service)
  const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? `/agents/${encodeURIComponent(targetId)}` : '/agents'
})

const noticeTone = computed(() => {
  if (props.service?.status === 'failed') return 'danger'
  if (needsUpgrade.value || props.service?.status === 'degraded' || props.service?.status === 'deleting') return 'warning'
  return 'info'
})

const noticeText = computed(() => {
  if (props.service?.status === 'deleting') return t('serviceCenter.deleting.cardNotice')
  if (needsUpgrade.value) return t('serviceCenter.needsUpgrade.cardNotice')
  if (props.service?.cutover) {
    return props.service.cutover.mode === 'parallel'
      ? t('serviceCenter.cutover.cardParallelNotice')
      : t('serviceCenter.cutover.cardReplaceNotice')
  }
  if (props.service?.status === 'failed' || props.service?.status === 'degraded') {
    return props.service.status_reason || t('serviceCenter.status.attentionFallback')
  }
  return ''
})

const menuItems = computed(() => {
  const items = [
    { id: 'edit', label: t('serviceCenter.actions.editSettings') },
    { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: props.service?.status === 'deleting' }
  ]
  if (canRetry.value) {
    items.push({ id: 'retry', label: t('serviceCenter.actions.retry') })
  }
  items.push({
    id: 'delete',
    label: t('serviceCenter.actions.delete'),
    danger: true,
    separatorBefore: true
  })
  return items
})

function handleMenuSelect(item) {
  const id = typeof item === 'string' ? item : item?.id
  if (id) emit(id, props.service)
}
</script>

<style scoped>
.svc-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
  min-width: 0;
}

.svc-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-sm);
}

.svc-card--selected {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary-50) 35%, var(--color-bg-surface));
}

.svc-card--disabled {
  opacity: 0.78;
}

.svc-card--attention {
  border-color: color-mix(in srgb, var(--color-warning) 45%, var(--color-border-default));
}

.svc-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.svc-card__identity {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
  flex: 1;
}

.svc-card__check {
  display: inline-flex;
  align-items: center;
  cursor: pointer;
}

.svc-card__checkbox {
  width: 15px;
  height: 15px;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.svc-card__name {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.svc-card__name:hover {
  color: var(--color-primary);
}

.svc-card__head-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.svc-card__entry-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-card__entry {
  min-width: 0;
  flex: 1;
  overflow: hidden;
}

.svc-card__open-link {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
  flex-shrink: 0;
}

.svc-card__open-link:hover {
  text-decoration: underline;
}

.svc-card__meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2) var(--space-3);
  min-width: 0;
}

.svc-card__meta-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.svc-card__meta-item--wide {
  grid-column: 1 / -1;
}

.svc-card__meta-label {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.svc-card__meta-value {
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-card__meta-value--mono {
  font-family: var(--font-mono);
}

.svc-card__arrow {
  color: var(--color-text-muted);
  margin: 0 2px;
}

.svc-card__traffic {
  min-width: 0;
}

.svc-card__traffic-empty {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
}

.svc-card__traffic-nodata {
  color: var(--color-text-tertiary);
}

.svc-card__notice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.svc-card__notice--warning {
  background: var(--color-warning-50);
  color: var(--color-text-primary);
  border: 1px solid color-mix(in srgb, var(--color-warning) 28%, transparent);
}

.svc-card__notice--danger {
  background: var(--color-danger-50);
  color: var(--color-danger);
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, transparent);
}

.svc-card__notice--info {
  background: var(--color-primary-50);
  color: var(--color-text-primary);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, transparent);
}

.svc-card__notice-text {
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-card__notice-link {
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
  flex-shrink: 0;
}

.svc-card__notice-link:hover {
  text-decoration: underline;
}

.svc-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.svc-card__tag {
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-card__tag:hover {
  border-color: var(--color-primary-300);
  color: var(--color-primary);
}

@media (max-width: 640px) {
  .svc-card__head {
    flex-wrap: wrap;
  }

  .svc-card__head-actions {
    width: 100%;
    justify-content: flex-end;
  }
}
</style>
