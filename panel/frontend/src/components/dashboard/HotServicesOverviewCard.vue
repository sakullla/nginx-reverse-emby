<template>
  <OverviewList
    v-model="order"
    class="hot-services"
    data-testid="dashboard-hot-services"
    icon="i-ph-stack"
    :title="t('overview.hotServices.title')"
    to="/services"
    :link-label="t('overview.hotServices.viewAll')"
    link-test-id="hot-services-view-all"
    :sortable="canRank"
  >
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

    <ul v-else-if="rows.length" class="overview-list__items">
      <li
        v-for="row in rows"
        :key="row.id"
        class="overview-list__row"
        data-testid="hot-service-row"
        :data-status="row.status"
      >
        <span class="overview-list__glyph" :title="row.kindLabel" aria-hidden="true">
          <span :class="row.kind === 'port' ? 'i-ph-plugs-connected-duotone' : 'i-ph-globe-duotone'"></span>
        </span>
        <div class="hot-services__main">
          <div class="hot-services__title-line">
            <RouterLink
              :to="row.to"
              class="hot-services__link"
              data-testid="hot-service-link"
            >
              <span class="hot-services__name" :title="row.name">{{ row.name }}</span>
              <span class="visually-hidden">{{ row.kindLabel }}</span>
            </RouterLink>
            <StatusPill :status="row.pillStatus" :label="row.statusLabel" size="sm" />
          </div>
          <span v-if="row.entry" class="hot-services__entry tabular-nums" :title="row.entry">
            {{ row.entry }}
          </span>
        </div>

        <div class="hot-services__aside">
          <span v-if="showTraffic && row.trafficLabel" class="overview-list__value">
            <span class="tabular-nums">
              {{ row.trafficLabel }}
            </span>
            <span v-if="row.trafficShare > 0" class="overview-list__bar" aria-hidden="true">
              <span
                class="overview-list__bar-fill"
                :class="`overview-list__bar-fill--${row.barTone}`"
                :style="{ width: `${row.trafficShare}%` }"
              ></span>
            </span>
          </span>
          <RouterLink
            v-if="row.attention"
            :to="row.diagnoseTo"
            class="hot-services__diagnose"
            :aria-label="t('overview.hotServices.diagnoseService', { name: row.name })"
            data-testid="hot-service-diagnose"
          >
            {{ t('overview.hotServices.diagnose') }}
          </RouterLink>
        </div>

        <span v-if="!row.attention" class="overview-list__chevron i-ph-caret-right" aria-hidden="true"></span>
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
  </OverviewList>
</template>

<script setup>
import { computed, ref } from 'vue'
import OverviewList from './OverviewList.vue'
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
const order = ref('priority')

function trafficBytes(service) {
  const value = service?.traffic?.used_bytes
  if (value == null || value === '' || !Number.isFinite(Number(value))) return null
  return Math.max(0, Number(value))
}

function hasEntryInfo(service = {}) {
  const entry = service?.entry
  if (!entry || typeof entry !== 'object') return false
  if (service.kind === 'port') {
    return Number(entry.listen_port) > 0 || Boolean(String(entry.protocol || '').trim())
  }
  return Boolean(String(entry.frontend_url || '').trim())
}

// The attention endpoint returns lightweight references. Join by id before
// slicing so a busy incident list cannot displace every service with traffic.
const candidates = computed(() => {
  const byId = new Map()
  for (const item of props.attentionServices) {
    if (item?.id == null) continue
    const key = String(item.id)
    byId.set(key, { key, service: item, isAttention: true })
  }
  for (const item of props.services) {
    if (item?.id == null) continue
    const key = String(item.id)
    const previous = byId.get(key)
    byId.set(key, {
      key,
      service: previous ? { ...previous.service, ...item } : item,
      isAttention: previous?.isAttention || ATTENTION_STATUSES.has(String(item.status || '').toLowerCase())
    })
  }
  return [...byId.values()].map(row => ({ ...row, bytes: trafficBytes(row.service) }))
})

const canRank = computed(() => props.showTraffic && candidates.value.some(row => row.bytes > 0))

const rows = computed(() => {
  const ordered = canRank.value && order.value === 'traffic'
    ? candidates.value.filter(row => row.bytes != null).sort((a, b) => b.bytes - a.bytes)
    : candidates.value
  const mapped = ordered.slice(0, MAX_ROWS).map(({ key, service, isAttention, bytes }) => {
    const rawStatus = String(service.status || '').trim().toLowerCase()
    const unknownAttentionStatus = !rawStatus && isAttention
    const status = rawStatus || (unknownAttentionStatus ? 'attention' : 'active')
    const pillStatus = unknownAttentionStatus ? 'warning' : status
    const statusLabel = unknownAttentionStatus ? t('overview.hotServices.statusAttention') : ''
    const encoded = encodeURIComponent(key)
    const kind = service.kind === 'port' ? 'port' : 'web'
    const attention = isAttention || ATTENTION_STATUSES.has(status)
    const barTone = status === 'failed' ? 'danger' : attention ? 'warning' : 'primary'
    return {
      id: key,
      kind,
      name: serviceDisplayName(service, t),
      entry: hasEntryInfo(service) ? serviceEntrySummary(service) : '',
      status,
      pillStatus,
      statusLabel,
      attention,
      kindLabel: t(kind === 'port' ? 'overview.hotServices.kindPort' : 'overview.hotServices.kindWeb'),
      usedBytes: bytes,
      trafficLabel: bytes != null ? formatBytes(bytes) : '',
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
.hot-services__main {
  display: grid;
  gap: var(--space-0-5);
  flex: 1;
  min-width: 0;
}

.hot-services__title-line,
.hot-services__aside {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.hot-services__title-line > :deep(.status-pill),
.hot-services__aside {
  flex-shrink: 0;
}

.hot-services__link {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.hot-services__link::after {
  content: '';
  position: absolute;
  inset: 0;
}

.hot-services__link:focus-visible { outline: none; }
.hot-services__link:focus-visible::after {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -3px;
  border-radius: var(--radius-control);
}

.overview-list__row:hover .hot-services__link { color: var(--color-primary); }

.hot-services__name,
.hot-services__entry {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hot-services__entry {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.hot-services__diagnose {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  min-height: var(--control-height-sm);
  padding-inline: var(--space-1-5);
  border-radius: var(--radius-sm);
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
}

.hot-services__diagnose:hover { background: var(--color-primary-subtle); }

@container (max-width: 440px) {
  .hot-services__title-line {
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-1-5);
  }

  .hot-services__name,
  .hot-services__entry {
    overflow-wrap: anywhere;
    white-space: normal;
  }

  .hot-services__aside {
    flex-direction: column;
    align-items: flex-end;
    gap: var(--space-0-5);
  }

  .hot-services__diagnose { padding-inline: var(--space-1); }
}
</style>
