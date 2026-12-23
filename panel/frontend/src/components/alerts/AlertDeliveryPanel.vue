<template>
  <SectionCard
    class="alerts-panel"
    :title="t('settings.alerts.historyTitle')"
    :heading-tag="embedded ? 'h3' : 'h2'"
    data-testid="alert-deliveries-section"
  >
    <template #description>
      <span class="alerts-section-desc">
        {{ t('settings.alerts.historyHint') }}
        <InfoTip :label="t('settings.alerts.historyTitle')" :content="t('settings.alerts.historyDesc')" placement="bottom" />
      </span>
    </template>

    <template #actions>
      <div class="alerts-history-actions">
        <BaseButton
          variant="ghost"
          size="sm"
          :disabled="loading"
          data-testid="delivery-refresh-btn"
          @click="$emit('refresh')"
        >
          <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
          <span>{{ t('common.refresh') }}</span>
        </BaseButton>
        <BaseButton
          variant="danger-soft"
          size="sm"
          :loading="clearing"
          :disabled="loading || (!deliveries.length && !hasActiveFilter)"
          data-testid="delivery-clear-btn"
          @click="$emit('clear')"
        >
          <span class="i-ph-trash" aria-hidden="true"></span>
          <span>{{ clearing ? t('settings.alerts.clearingHistory') : t('settings.alerts.clearHistoryBtn') }}</span>
        </BaseButton>
      </div>
    </template>

    <div class="delivery-filters">
      <FilterToolbar
        :search="searchQuery"
        :search-placeholder="t('settings.alerts.searchPlaceholder')"
        :search-label="t('settings.alerts.searchAria')"
        :segments="timeRangeSegments"
        :segment="timeRange"
        :segment-label="t('settings.alerts.timeRangeAria')"
        :chips="activeFilterChips"
        data-testid="delivery-search-input"
        @update:search="$emit('update:searchQuery', $event)"
        @update:segment="$emit('update:timeRange', $event)"
        @remove-chip="$emit('remove-chip', $event)"
        @clear-all="$emit('reset-filters')"
      />

      <div class="delivery-filters__row">
        <div
          class="delivery-status-segmented"
          role="group"
          :aria-label="t('settings.alerts.filterStatusAria')"
          data-testid="delivery-status-filter"
        >
          <button
            v-for="opt in statusFilterOptions"
            :key="opt.value || 'all'"
            type="button"
            class="delivery-status-segmented__item"
            :class="{ 'delivery-status-segmented__item--active': statusFilter === opt.value }"
            :aria-pressed="statusFilter === opt.value ? 'true' : 'false'"
            :data-status="opt.value"
            @click="$emit('update:statusFilter', opt.value)"
          >
            {{ opt.label }}
          </button>
        </div>

        <div class="delivery-filters__selects">
          <BaseSelect
            v-if="serviceFilterOptions.length > 1 || Boolean(serviceFilter)"
            :model-value="serviceFilter"
            class="delivery-filter-select"
            size="sm"
            :options="serviceFilterOptions"
            :aria-label="t('settings.alerts.filterServiceAria')"
            data-testid="delivery-service-filter"
            @update:model-value="$emit('update:serviceFilter', $event)"
          />
          <BaseSelect
            :model-value="channelFilter"
            class="delivery-filter-select"
            size="sm"
            :options="channelFilterOptions"
            :aria-label="t('settings.alerts.filterChannelAria')"
            data-testid="delivery-channel-filter"
            @update:model-value="$emit('update:channelFilter', $event)"
          />
          <BaseSelect
            :model-value="eventFilter"
            class="delivery-filter-select"
            size="sm"
            :options="eventFilterOptions"
            :aria-label="t('settings.alerts.filterEventAria')"
            data-testid="delivery-event-filter"
            @update:model-value="$emit('update:eventFilter', $event)"
          />
        </div>
      </div>
    </div>

    <div class="alerts-history-body">
      <SkeletonList
        v-if="loading && !deliveries.length"
        variant="rows"
        :count="3"
        :label="t('settings.alerts.loadingDeliveries')"
      />
      <ErrorState
        v-else-if="error"
        compact
        :title="t('settings.alerts.errorLoadDeliveries')"
        :message="error"
        :retrying="loading"
        @retry="$emit('refresh')"
      />
      <div v-else-if="!deliveries.length" class="alerts-history-empty" data-testid="deliveries-empty">
        <span class="alerts-history-empty__icon" aria-hidden="true">
          <span :class="hasActiveFilter ? 'i-ph-magnifying-glass' : 'i-ph-bell-z'"></span>
        </span>
        <p class="alerts-history-empty__text">
          {{ hasActiveFilter ? t('settings.alerts.filteredEmptyDeliveries') : t('settings.alerts.emptyDeliveries') }}
        </p>
        <p v-if="!hasActiveFilter" class="alerts-history-empty__hint">
          {{ t('settings.alerts.emptyDeliveriesHint') }}
        </p>
        <BaseButton
          v-if="hasActiveFilter"
          variant="secondary"
          size="sm"
          data-testid="delivery-reset-filters-btn"
          @click="$emit('reset-filters')"
        >
          {{ t('settings.alerts.resetFilters') }}
        </BaseButton>
      </div>
      <div v-else class="alerts-delivery-list">
        <div
          v-for="item in deliveries"
          :key="item.id"
          role="button"
          tabindex="0"
          class="alert-delivery-row"
          :class="{
            'alert-delivery-row--failed': item.status === 'failed',
            'alert-delivery-row--suppressed': item.status === 'suppressed'
          }"
          :aria-label="`${item.title || eventLabel(item.event_type, t)} - ${t('settings.alerts.inspectDeliveryHint')}`"
          data-testid="alert-delivery-row"
          @click="$emit('inspect', item)"
          @keydown.enter.prevent="$emit('inspect', item)"
          @keydown.space.prevent="$emit('inspect', item)"
        >
          <div class="alert-delivery-row__main">
            <div class="alert-delivery-row__head">
              <BaseBadge :tone="deliveryStatusTone(item.status)" dot size="sm">
                {{ deliveryStatusLabel(item.status, t) }}
              </BaseBadge>
              <strong class="alert-delivery-row__title">{{ item.title || eventLabel(item.event_type, t) }}</strong>
              <span class="alert-delivery-row__channel">
                {{ item.channel_name }} · {{ channelTypeLabel(item.channel_type, t) }}
              </span>
            </div>

            <p v-if="item.summary" class="alert-delivery-row__summary">{{ item.summary }}</p>

            <div
              v-if="item.affected_services?.length"
              class="alert-delivery-row__services"
              data-testid="delivery-row-services"
            >
              <span class="alert-delivery-row__services-label">
                {{ t('settings.alerts.affectedServicesLabel') }}:
              </span>
              <component
                :is="hasRouter ? RouterLink : 'a'"
                v-for="svc in item.affected_services.slice(0, 3)"
                :key="svc.id"
                v-bind="hasRouter ? { to: deliveryServiceLink(svc.id, item) } : { href: deliveryServiceLink(svc.id, item) }"
                class="alert-service-chip"
                data-testid="delivery-service-chip"
                @click.stop
              >
                <span class="alert-service-chip__kind">{{ serviceKindLabel(svc.kind) }}</span>
                <span class="alert-service-chip__name">{{ svc.name || `#${svc.id}` }}</span>
              </component>
              <span v-if="item.affected_services.length > 3" class="alert-service-chip alert-service-chip--more">
                {{ t('settings.alerts.affectedServicesMore', { count: item.affected_services.length - 3 }) }}
              </span>
            </div>

            <p v-if="item.error_message" class="alert-delivery-row__error">{{ item.error_message }}</p>
          </div>

          <div class="alert-delivery-row__side">
            <BaseButton
              v-if="item.status === 'failed'"
              variant="secondary"
              size="sm"
              :loading="retryingDeliveryId === item.id"
              data-testid="delivery-retry-btn"
              @click.stop="$emit('retry', item)"
            >
              <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
              <span>{{ retryingDeliveryId === item.id ? t('settings.alerts.retryingBtn') : t('settings.alerts.retryBtn') }}</span>
            </BaseButton>
            <div class="alert-delivery-row__meta">
              <span class="alert-delivery-row__event">{{ eventLabel(item.event_type, t) }}</span>
              <span>{{ t('settings.alerts.attemptsLabel', { count: item.attempts }) }}</span>
              <span>{{ formatDateTime(item.created_at, locale) }}</span>
            </div>
            <span class="i-ph-caret-right alert-delivery-row__chevron" aria-hidden="true"></span>
          </div>
        </div>
      </div>

      <nav
        v-if="showPagination"
        class="delivery-pagination"
        :aria-label="t('settings.alerts.paginationAria')"
        data-testid="delivery-pagination"
      >
        <span class="delivery-pagination__summary">
          {{ t('settings.alerts.paginationSummary', { page, totalPages, total: effectiveTotal }) }}
        </span>
        <div class="delivery-pagination__actions">
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="loading || page <= 1"
            data-testid="delivery-page-prev"
            @click="$emit('page-change', page - 1)"
          >
            {{ t('settings.alerts.paginationPrev') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="loading || !canGoNext"
            data-testid="delivery-page-next"
            @click="$emit('page-change', page + 1)"
          >
            {{ t('settings.alerts.paginationNext') }}
          </BaseButton>
        </div>
      </nav>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, inject } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import {
  BaseBadge,
  BaseButton,
  BaseSelect,
  ErrorState,
  FilterToolbar,
  InfoTip,
  SectionCard,
  SkeletonList
} from '../base'
import { deliveryServiceLink } from '../service/detail/serviceContext.js'
import {
  TIME_RANGE_PRESETS,
  channelTypeLabel,
  deliveryStatusLabel,
  deliveryStatusTone,
  eventLabel,
  formatDateTime
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  embedded: { type: Boolean, default: true },
  deliveries: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  clearing: { type: Boolean, default: false },
  error: { type: String, default: '' },
  retryingDeliveryId: { type: [String, Number], default: '' },
  searchQuery: { type: String, default: '' },
  timeRange: { type: String, default: '' },
  statusFilter: { type: String, default: '' },
  channelFilter: { type: String, default: '' },
  eventFilter: { type: String, default: '' },
  serviceFilter: { type: String, default: '' },
  channelFilterOptions: { type: Array, default: () => [] },
  eventFilterOptions: { type: Array, default: () => [] },
  serviceFilterOptions: { type: Array, default: () => [] },
  hasActiveFilter: { type: Boolean, default: false },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 50 },
  total: { type: Number, default: 0 },
  hasMore: { type: Boolean, default: false }
})

defineEmits([
  'refresh',
  'clear',
  'inspect',
  'retry',
  'reset-filters',
  'remove-chip',
  'page-change',
  'update:searchQuery',
  'update:timeRange',
  'update:statusFilter',
  'update:channelFilter',
  'update:eventFilter',
  'update:serviceFilter'
])

const { locale, t } = useI18n()
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')

const statusFilterOptions = computed(() => [
  { value: '', label: t('common.allStatus') },
  { value: 'sent', label: t('common.succeeded') },
  { value: 'failed', label: t('common.failed') },
  { value: 'suppressed', label: t('settings.alerts.statusSuppressed') }
])

const timeRangeSegments = computed(() =>
  TIME_RANGE_PRESETS.map((preset) => ({
    value: preset.value,
    label: t(`settings.alerts.${preset.key}`)
  }))
)

const activeFilterChips = computed(() => {
  const chips = []
  if (props.searchQuery.trim()) {
    chips.push({ key: 'q', label: t('settings.alerts.filterChipQuery', { value: props.searchQuery.trim() }) })
  }
  if (props.timeRange) {
    const preset = TIME_RANGE_PRESETS.find((item) => item.value === props.timeRange)
    if (preset) {
      chips.push({ key: 'range', label: t('settings.alerts.filterChipRange', { value: t(`settings.alerts.${preset.key}`) }) })
    }
  }
  if (props.statusFilter) {
    chips.push({ key: 'status', label: t('settings.alerts.filterChipStatus', { value: deliveryStatusLabel(props.statusFilter, t) }) })
  }
  if (props.channelFilter) {
    const opt = props.channelFilterOptions.find((item) => item.value === props.channelFilter)
    chips.push({ key: 'channel', label: t('settings.alerts.filterChipChannel', { value: opt?.label || props.channelFilter }) })
  }
  if (props.eventFilter) {
    chips.push({ key: 'event', label: t('settings.alerts.filterChipEvent', { value: eventLabel(props.eventFilter, t) }) })
  }
  if (props.serviceFilter) {
    const opt = props.serviceFilterOptions.find((item) => item.value === props.serviceFilter)
    chips.push({ key: 'service', label: t('settings.alerts.filterChipService', { value: opt?.label || `#${props.serviceFilter}` }) })
  }
  return chips
})

const effectiveTotal = computed(() => Math.max(props.total, props.deliveries.length))
const totalPages = computed(() => Math.max(1, Math.ceil(effectiveTotal.value / Math.max(1, props.pageSize))))
const canGoNext = computed(() => props.hasMore || props.page < totalPages.value)
const showPagination = computed(() => props.page > 1 || canGoNext.value || effectiveTotal.value > props.pageSize)

function serviceKindLabel(kind) {
  return kind === 'port' ? t('settings.alerts.serviceKindPort') : t('settings.alerts.serviceKindWeb')
}
</script>

<style scoped>
.alerts-section-desc {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}

.alerts-history-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.delivery-filters {
  display: grid;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.delivery-filters__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2-5);
  flex-wrap: wrap;
}

.delivery-status-segmented {
  display: inline-flex;
  align-items: stretch;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-control-lg);
  background: var(--color-bg-hover);
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}

.delivery-status-segmented__item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: calc(var(--control-height-sm) - 6px);
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.delivery-status-segmented__item:hover {
  color: var(--color-text-primary);
}

.delivery-status-segmented__item--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-sm), 0 0 0 1px var(--color-border-subtle);
}

.delivery-status-segmented__item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.delivery-filters__selects {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  flex: 1 1 auto;
  justify-content: flex-end;
  min-width: 0;
}

.delivery-filter-select {
  min-width: 9.5rem;
  max-width: 14rem;
}

.alerts-history-body {
  display: grid;
  gap: var(--space-3);
}

.alerts-history-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-8) var(--space-4);
  text-align: center;
}

.alerts-history-empty__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.5rem;
  height: 2.5rem;
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: 1.25rem;
}

.alerts-history-empty__text {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.alerts-history-empty__hint {
  margin: 0;
  max-width: 30rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.55;
}

.alerts-delivery-list {
  display: grid;
  gap: var(--space-2);
}

.alert-delivery-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  cursor: pointer;
  min-width: 0;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.alert-delivery-row:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.alert-delivery-row:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alert-delivery-row--failed {
  border-left: 3px solid var(--color-danger-solid);
}

.alert-delivery-row--suppressed {
  border-left: 3px solid var(--color-warning-solid);
}

.alert-delivery-row__main {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  flex: 1;
}

.alert-delivery-row__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-width: 0;
}

.alert-delivery-row__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  min-width: 0;
  overflow-wrap: anywhere;
}

.alert-delivery-row__channel {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alert-delivery-row__summary {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.alert-delivery-row__services {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.alert-delivery-row__services-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alert-service-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border-radius: var(--radius-pill);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.alert-service-chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.alert-service-chip__kind {
  color: var(--color-text-tertiary);
  font-size: 0.7rem;
}

.alert-service-chip--more {
  color: var(--color-text-tertiary);
}

.alert-delivery-row__error {
  margin: 0;
  padding: var(--space-1-5) var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.alert-delivery-row__side {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  flex-shrink: 0;
}

.alert-delivery-row__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.alert-delivery-row__event {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.alert-delivery-row__chevron {
  color: var(--color-text-muted);
  font-size: 0.9rem;
}

.delivery-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  flex-wrap: wrap;
}

.delivery-pagination__summary {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.delivery-pagination__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

@media (max-width: 768px) {
  .delivery-filters__selects {
    justify-content: flex-start;
    width: 100%;
  }

  .delivery-filter-select {
    flex: 1 1 8.5rem;
    max-width: none;
  }

  .alert-delivery-row {
    flex-direction: column;
    align-items: stretch;
  }

  .alert-delivery-row__side {
    justify-content: space-between;
    padding-top: var(--space-2);
    border-top: 1px solid var(--color-border-subtle);
  }

  .alert-delivery-row__meta {
    align-items: flex-start;
  }
}
</style>
