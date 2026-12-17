<template>
  <div class="attention-bar" :class="{ 'attention-bar--alert': signals.length > 0 }">
    <template v-if="signals.length > 0">
      <span class="attention-bar__label">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
          <line x1="12" y1="9" x2="12" y2="13" />
          <line x1="12" y1="17" x2="12.01" y2="17" />
        </svg>
        {{ t('overview.attention.label') }}
      </span>
      <div class="attention-bar__chips">
        <RouterLink
          v-for="signal in signals"
          :key="signal.key"
          :to="signal.to"
          class="attention-bar__chip"
          :class="signal.tone ? `attention-bar__chip--${signal.tone}` : ''"
          :data-testid="`attention-${signal.key}`"
        >
          <span class="attention-bar__chip-count">{{ signal.count }}</span>
          <span class="attention-bar__chip-text">{{ signal.label }}</span>
          <span v-if="signal.affectedCount > 0" class="attention-bar__chip-sub">
            {{ t('overview.attention.affectedServicesHint', { count: signal.affectedCount }) }}
          </span>
          <span class="attention-bar__chip-arrow" aria-hidden="true">→</span>
        </RouterLink>
      </div>
    </template>
    <template v-else-if="attention">
      <span class="attention-bar__ok" data-testid="attention-ok">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" />
          <path d="M22 4 12 14.01l-3-3" />
        </svg>
        {{ t('overview.attention.allClear') }}
      </span>
    </template>
    <template v-else-if="!showAttentionError">
      <span class="attention-bar__loading">{{ t('overview.attention.loading') }}</span>
    </template>
    <div v-if="showAttentionError" class="attention-bar__error-group">
      <span class="attention-bar__error" data-testid="attention-error" role="alert">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <circle cx="12" cy="12" r="10" />
          <line x1="12" y1="8" x2="12" y2="12" />
          <line x1="12" y1="16" x2="12.01" y2="16" />
        </svg>
        {{ t('overview.attention.error') }}
      </span>
      <button type="button" class="btn btn--secondary btn--sm attention-bar__retry" data-testid="attention-retry" @click="emit('retry')">
        {{ t('overview.attention.retry') }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'

const props = defineProps({
  attention: { type: Object, default: null },
  agents: { type: Array, default: () => [] },
  error: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()

const ATTENTION_SERVICE_STATUS_KEYS = ['failed', 'degraded', 'blocked']

const showAttentionError = computed(() => Boolean(props.error && !props.attention))

function groupedServiceTarget(byStatus, keys) {
  if (!byStatus || typeof byStatus !== 'object') return '/services'
  const nonZero = keys.filter((key) => Number(byStatus[key]) > 0)
  return nonZero.length === 1 ? `/services?status=${encodeURIComponent(nonZero[0])}` : '/services'
}

function agentTarget(group, fallback = '/agents') {
  const ids = group?.agent_ids || []
  return ids.length === 1 ? `/agents/${encodeURIComponent(ids[0])}` : fallback
}

function uniqueAffectedCount(items) {
  if (!Array.isArray(items) || !items.length) return 0
  const ids = new Set()
  for (const item of items) {
    if (item?.id != null) ids.add(item.id)
  }
  return ids.size
}

const needsUpgradeAgents = computed(() =>
  (Array.isArray(props.agents) ? props.agents : []).filter(
    (agent) => agent?.needs_upgrade === true || agent?.config_blocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE
  )
)

const signals = computed(() => {
  const a = props.attention
  const list = []

  const attentionServices = Array.isArray(a?.services?.attention) ? a.services.attention : []
  if (attentionServices.length > 0) {
    const to = attentionServices.length === 1 && attentionServices[0]?.id != null
      ? `/services/${encodeURIComponent(attentionServices[0].id)}`
      : groupedServiceTarget(a?.services?.by_status, ATTENTION_SERVICE_STATUS_KEYS)
    list.push({
      key: 'services',
      count: attentionServices.length,
      label: t('overview.attention.servicesAttention', { count: attentionServices.length }),
      to,
      tone: 'danger',
      affectedCount: 0
    })
  }

  if (needsUpgradeAgents.value.length > 0) {
    const ids = needsUpgradeAgents.value.map((agent) => agent.id).filter(Boolean)
    const to = ids.length === 1 ? `/agents/${encodeURIComponent(ids[0])}` : '/agents'
    list.push({
      key: 'upgrade',
      count: needsUpgradeAgents.value.length,
      label: t('overview.attention.nodesNeedUpgrade', { count: needsUpgradeAgents.value.length }),
      to,
      tone: 'warning',
      affectedCount: 0
    })
  }

  if (!a) return list

  if (a.offline?.count > 0) {
    list.push({
      key: 'offline',
      count: a.offline.count,
      label: t('overview.attention.nodesOffline', { count: a.offline.count }),
      to: '/agents?status=offline',
      tone: 'danger',
      affectedCount: uniqueAffectedCount(a.offline.affected_services)
    })
  }
  if (a.blocked?.count > 0) {
    list.push({
      key: 'blocked',
      count: a.blocked.count,
      label: t('overview.attention.nodesBlocked', { count: a.blocked.count }),
      to: agentTarget(a.blocked),
      tone: 'danger',
      affectedCount: uniqueAffectedCount(a.blocked.affected_services)
    })
  }
  if (a.expiring_certs?.count > 0) {
    const certAffected = (a.expiring_certs.items || []).flatMap((item) => item?.affected_services || [])
    list.push({
      key: 'certs',
      count: a.expiring_certs.count,
      label: t('overview.attention.certsExpiring', { count: a.expiring_certs.count }),
      to: '/certs?expiring=true',
      tone: 'warning',
      affectedCount: uniqueAffectedCount(certAffected)
    })
  }
  if (a.sync_failed?.count > 0) {
    list.push({
      key: 'sync',
      count: a.sync_failed.count,
      label: t('overview.attention.nodesSyncFailed', { count: a.sync_failed.count }),
      to: agentTarget(a.sync_failed, '/agents?status=failed'),
      tone: 'danger',
      affectedCount: uniqueAffectedCount(a.sync_failed.affected_services)
    })
  }
  return list
})
</script>

<style scoped>
.attention-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-3) var(--space-2-5) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-xs);
  min-height: 52px;
  box-sizing: border-box;
}

.attention-bar--alert {
  border-color: color-mix(in srgb, var(--color-warning) 30%, var(--color-border-default));
  background:
    linear-gradient(90deg, var(--color-warning-50), transparent 45%),
    var(--color-bg-surface);
}

.attention-bar__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  flex-shrink: 0;
}

.attention-bar__label svg {
  padding: 5px;
  box-sizing: content-box;
  border-radius: var(--radius-md);
  background: var(--color-warning-subtle);
  color: var(--color-warning);
}

.attention-bar__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-width: 0;
}

.attention-bar__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 1.875rem;
  padding: 0.2rem var(--space-2-5) 0.2rem var(--space-1);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-xs);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  box-sizing: border-box;
  max-width: 100%;
  transition: border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.attention-bar__chip:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.attention-bar__chip-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.375rem;
  height: 1.375rem;
  padding: 0 0.3rem;
  box-sizing: border-box;
  border-radius: var(--radius-sm);
  background: var(--color-danger-subtle);
  color: var(--color-danger);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.attention-bar__chip--warning .attention-bar__chip-count {
  background: var(--color-warning-subtle);
  color: var(--color-warning);
}

.attention-bar__chip-sub {
  padding-left: var(--space-1);
  border-left: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
}

.attention-bar__chip-arrow {
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.attention-bar__chip:hover .attention-bar__chip-arrow {
  transform: translateX(2px);
}

.attention-bar__ok {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: color-mix(in srgb, var(--color-success, #34d399) 75%, var(--color-text-primary));
}

.attention-bar__loading {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.attention-bar__error-group {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.attention-bar__error {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-danger, #ef4444);
}

.attention-bar__retry {
  flex-shrink: 0;
}

@media (max-width: 640px) {
  .attention-bar {
    align-items: flex-start;
    flex-direction: column;
    gap: var(--space-2);
  }
}
</style>
