<template>
  <section class="hot-services" data-testid="dashboard-hot-services" :aria-labelledby="headingId">
    <header class="hot-services__header">
      <div class="hot-services__heading">
        <span class="hot-services__heading-icon" aria-hidden="true">
          <span class="i-ph-squares-four"></span>
        </span>
        <h2 :id="headingId">{{ t('overview.hotServices.title') }}</h2>
      </div>
      <RouterLink to="/services" class="hot-services__all" data-testid="hot-services-view-all">
        <span>{{ t('overview.hotServices.viewAll') }}</span>
        <span class="i-ph-arrow-up-right" aria-hidden="true"></span>
      </RouterLink>
    </header>

    <SkeletonList
      v-if="loading && !rows.length"
      variant="rows"
      :count="3"
      :label="t('overview.hotServices.loading')"
    />

    <ErrorState
      v-else-if="error && !rows.length"
      compact
      data-testid="hot-services-error"
      :title="t('overview.hotServices.errorTitle')"
      :message="error"
      :retrying="retrying"
      @retry="emit('retry')"
    />

    <ul v-else-if="rows.length" class="hot-services__list">
      <li
        v-for="row in rows"
        :key="row.id"
        class="hot-services__item"
        :class="[
          { 'hot-services__item--attention': row.attention },
          row.attention ? `hot-services__item--${row.status === 'failed' ? 'danger' : 'warning'}` : null
        ]"
        data-testid="hot-service-row"
        :data-status="row.status"
      >
        <span
          class="hot-services__kind"
          :class="`hot-services__kind--${row.kind}`"
          aria-hidden="true"
        >
          <span class="hot-services__kind-icon" :class="row.kind === 'port' ? 'i-ph-arrows-left-right' : 'i-ph-globe'"></span>
          <span>{{ row.kind === 'port' ? t('overview.hotServices.kindPort') : t('overview.hotServices.kindWeb') }}</span>
        </span>

        <div class="hot-services__main">
          <RouterLink
            :to="row.to"
            class="hot-services__link"
            data-testid="hot-service-link"
          >
            <span class="hot-services__name" :title="row.name">{{ row.name }}</span>
          </RouterLink>
          <span v-if="row.entry" class="hot-services__entry tabular-nums" :title="row.entry">
            {{ row.entry }}
          </span>
        </div>

        <div class="hot-services__aside">
          <StatusPill :status="row.pillStatus" :label="row.statusLabel" size="sm" />
          <span v-if="showTraffic && row.trafficLabel" class="hot-services__traffic-box">
            <span class="hot-services__traffic tabular-nums">
              {{ row.trafficLabel }}
            </span>
            <span v-if="row.trafficShare > 0" class="hot-services__bar" aria-hidden="true">
              <span
                class="hot-services__bar-fill"
                :class="`hot-services__bar-fill--${row.barTone}`"
                :style="{ width: `${row.trafficShare}%` }"
              ></span>
            </span>
          </span>
          <RouterLink
            v-if="row.attention"
            :to="row.diagnoseTo"
            class="hot-services__diagnose"
            :class="{ 'hot-services__diagnose--danger': row.status === 'failed' }"
            data-testid="hot-service-diagnose"
          >
            {{ t('overview.hotServices.diagnose') }}
          </RouterLink>
        </div>

        <span class="hot-services__chevron i-ph-caret-right" aria-hidden="true"></span>
      </li>
    </ul>

    <EmptyState
      v-else
      compact
      data-testid="hot-services-empty"
      :title="t('overview.hotServices.emptyTitle')"
      :description="t('overview.hotServices.emptyDesc')"
    >
      <template #icon><span class="i-ph-squares-four" aria-hidden="true"></span></template>
      <template #actions>
        <BaseButton to="/services/new" variant="secondary" size="sm">
          {{ t('overview.hotServices.publishAction') }}
        </BaseButton>
      </template>
    </EmptyState>
  </section>
</template>

<script setup>
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import { formatBytes } from '../../utils/trafficStats'
import { serviceDisplayName, serviceEntrySummary } from '../service/list/servicePresenter'
import StatusPill from '../base/StatusPill.vue'
import SkeletonList from '../base/SkeletonList.vue'
import ErrorState from '../base/ErrorState.vue'
import EmptyState from '../base/EmptyState.vue'
import BaseButton from '../base/BaseButton.vue'

const MAX_ROWS = 5
const ATTENTION_STATUSES = new Set(['failed', 'degraded', 'blocked'])

const props = defineProps({
  services: { type: Array, default: () => [] },
  attentionServices: { type: Array, default: () => [] },
  showTraffic: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()
const headingId = `hot-services-${useId()}`

const attentionIdSet = computed(() => {
  const set = new Set()
  for (const item of props.attentionServices || []) {
    if (item?.id != null) set.add(String(item.id))
  }
  return set
})

function hasEntryInfo(service = {}) {
  const entry = service?.entry
  if (!entry || typeof entry !== 'object') return false
  if (service.kind === 'port') {
    return Number(entry.listen_port) > 0 || Boolean(String(entry.protocol || '').trim())
  }
  return Boolean(String(entry.frontend_url || '').trim())
}

const rows = computed(() => {
  const byId = new Map()
  const ordered = []

  // Prioritize attention services first so broken services stay visible alongside hot traffic.
  for (const raw of props.services || []) {
    if (raw?.id == null) continue
    byId.set(String(raw.id), raw)
  }

  for (const item of props.attentionServices || []) {
    if (item?.id == null) continue
    const key = String(item.id)
    const full = byId.get(key)
    const merged = full ? { ...item, ...full } : { ...item }
    ordered.push({ key, service: merged, isAttention: true })
  }

  const seen = new Set(ordered.map((entry) => entry.key))
  for (const raw of props.services || []) {
    if (raw?.id == null) continue
    const key = String(raw.id)
    if (seen.has(key)) continue
    seen.add(key)
    const isAttention = attentionIdSet.value.has(key) || ATTENTION_STATUSES.has(String(raw.status || '').toLowerCase())
    ordered.push({ key, service: raw, isAttention })
  }

  const mapped = ordered.slice(0, MAX_ROWS).map(({ key, service, isAttention }) => {
    const rawStatus = String(service.status || '').trim().toLowerCase()
    const unknownAttentionStatus = !rawStatus && isAttention
    const status = rawStatus || (unknownAttentionStatus ? 'attention' : 'active')
    const pillStatus = unknownAttentionStatus ? 'warning' : status
    const statusLabel = unknownAttentionStatus ? t('overview.hotServices.statusAttention') : ''
    const usedBytes = service?.traffic?.used_bytes
    const hasBytes = usedBytes != null && Number.isFinite(Number(usedBytes))
    const bytes = hasBytes ? Math.max(0, Number(usedBytes)) : 0
    const encoded = encodeURIComponent(key)
    const kind = service.kind === 'port' ? 'port' : 'web'
    const attention = isAttention || ATTENTION_STATUSES.has(status)
    const barTone = status === 'failed' ? 'danger' : attention ? 'warning' : kind
    return {
      id: key,
      kind,
      name: serviceDisplayName(service, t),
      entry: hasEntryInfo(service) ? serviceEntrySummary(service) : '',
      status,
      pillStatus,
      statusLabel,
      attention,
      usedBytes: hasBytes ? bytes : null,
      trafficLabel: hasBytes ? formatBytes(bytes) : '',
      barTone,
      to: `/services/${encoded}`,
      diagnoseTo: `/services/${encoded}?tab=diagnostics`
    }
  })

  let maxBytes = 0
  for (const row of mapped) {
    if (row.usedBytes != null && row.usedBytes > maxBytes) maxBytes = row.usedBytes
  }

  return mapped.map((row) => ({
    ...row,
    trafficShare: maxBytes > 0 && row.usedBytes > 0
      ? Math.max(6, Math.min(100, Math.round((row.usedBytes / maxBytes) * 100)))
      : 0
  }))
})
</script>

<style scoped>
.hot-services {
  display: flex;
  flex-direction: column;
  gap: var(--space-3-5);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    80% 45% at 100% 0%,
    color-mix(in srgb, var(--color-chart-1) 6%, transparent) 0%,
    transparent 70%
  );
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.hot-services__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-height: var(--control-height-sm);
}

.hot-services__heading {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.hot-services__heading-icon {
  display: grid;
  place-items: center;
  width: 1.875rem;
  height: 1.875rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-primary-200);
  color: var(--color-primary);
  font-size: 1rem;
}

.hot-services h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  line-height: var(--leading-tight);
}

.hot-services__all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  border-radius: var(--radius-full);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid transparent;
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.hot-services__all:hover {
  color: var(--color-primary);
  background: var(--color-primary-50);
  border-color: var(--color-primary-100);
}

.hot-services__all:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.hot-services__list {
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.hot-services__item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  margin-inline: calc(-1 * var(--space-3));
  border-radius: var(--radius-lg);
  border: 1px solid transparent;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.hot-services__item:hover,
.hot-services__item:focus-within {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
}

.hot-services__item--attention::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.45rem;
  bottom: 0.45rem;
  width: 3px;
  border-radius: var(--radius-full);
  background: var(--color-warning-solid);
  pointer-events: none;
}

.hot-services__item--danger::before {
  background: var(--color-danger-solid);
}

.hot-services__item--attention {
  padding-left: calc(var(--space-3) + 4px);
}

.hot-services__kind {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  min-width: 3.125rem;
  height: 1.4375rem;
  padding: 0 var(--space-2);
  flex-shrink: 0;
  border-radius: var(--radius-md);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  border: 1px solid transparent;
}

.hot-services__kind-icon {
  font-size: 0.75rem;
  flex-shrink: 0;
}

.hot-services__kind--web {
  color: var(--color-proto-http-text);
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
}

.hot-services__kind--port {
  color: var(--color-proto-tcp-text);
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
}

.hot-services__main {
  display: grid;
  gap: 1px;
  flex: 1;
  min-width: 0;
}

.hot-services__link {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hot-services__link::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--radius-lg);
}

.hot-services__link:focus-visible { outline: none; }
.hot-services__link:focus-visible::after { box-shadow: var(--shadow-focus); }

.hot-services__item:hover .hot-services__link {
  color: var(--color-primary);
}

.hot-services__name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hot-services__entry {
  font-family: var(--font-mono);
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hot-services__aside {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.hot-services__traffic-box {
  display: grid;
  justify-items: end;
  gap: 0.2rem;
  min-width: 4.5rem;
}

.hot-services__traffic {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  white-space: nowrap;
}

.hot-services__bar {
  width: 4.25rem;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.hot-services__bar-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.hot-services__bar-fill--web { background: linear-gradient(90deg, var(--color-chart-1), var(--color-chart-2)); }
.hot-services__bar-fill--port { background: linear-gradient(90deg, var(--color-chart-3), var(--color-chart-7)); }
.hot-services__bar-fill--warning { background: var(--color-meter-warning-gradient, var(--color-warning-solid)); }
.hot-services__bar-fill--danger { background: var(--color-meter-danger-gradient, var(--color-danger-solid)); }

.hot-services__diagnose {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  height: 1.5625rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-full);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
  white-space: nowrap;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.hot-services__diagnose:hover {
  background: var(--color-warning-solid);
  border-color: var(--color-warning-solid);
  color: var(--color-warning-on-solid);
}

.hot-services__diagnose--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.hot-services__diagnose--danger:hover {
  background: var(--color-danger-solid);
  border-color: var(--color-danger-solid);
  color: var(--color-danger-on-solid);
}

.hot-services__diagnose:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.hot-services__chevron {
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  opacity: 0.45;
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.hot-services__item:hover .hot-services__chevron,
.hot-services__item:focus-within .hot-services__chevron {
  opacity: 1;
  transform: translateX(2px);
  color: var(--color-primary);
}

@media (max-width: 640px) {
  .hot-services {
    padding: var(--space-4);
  }
  .hot-services__item {
    gap: var(--space-1-5);
    padding: var(--space-2-5) var(--space-2);
    margin-inline: calc(-1 * var(--space-2));
  }
  .hot-services__item--attention {
    padding-left: calc(var(--space-2) + 4px);
  }
  .hot-services__aside {
    gap: var(--space-1-5);
  }
  .hot-services__traffic-box {
    display: none;
  }
}

@media (max-width: 400px) {
  .hot-services__chevron {
    display: none;
  }
}
</style>
