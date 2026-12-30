<template>
  <section
    ref="section"
    class="delivery-history"
    :aria-label="t('settings.alerts.historyTitle')"
    data-testid="alert-deliveries-section"
  >
    <FilterToolbar
      compact
      :search="searchQuery"
      :search-placeholder="t('settings.alerts.searchPlaceholder')"
      :search-label="t('settings.alerts.searchAria')"
      :chips="activeFilterChips"
      :filter-title="t('settings.alerts.filterHistory')"
      data-testid="delivery-search-input"
      @update:search="$emit('update:searchQuery', $event)"
      @remove-chip="$emit('remove-chip', $event)"
      @clear-all="$emit('reset-filters')"
    >
      <template #after-segments>
        <BaseSegmented
          class="delivery-status"
          :options="statusFilterOptions"
          :model-value="statusFilter"
          :aria-label="t('settings.alerts.filterStatusAria')"
          size="sm"
          data-testid="delivery-status-filter"
          @update:model-value="$emit('update:statusFilter', $event)"
        />
      </template>
      <template #filters>
        <div class="delivery-filter">
          <span>{{ t('settings.alerts.timeRangeAria') }}</span>
          <BaseSelect
            :model-value="timeRange"
            :options="timeRangeOptions"
            :aria-label="t('settings.alerts.timeRangeAria')"
            :teleport="false"
            data-testid="delivery-time-filter"
            @update:model-value="$emit('update:timeRange', $event)"
          />
        </div>
        <div v-if="serviceFilterOptions.length > 1 || serviceFilter" class="delivery-filter">
          <span>{{ t('settings.alerts.filterServiceAria') }}</span>
          <BaseSelect
            :model-value="serviceFilter"
            :options="serviceFilterOptions"
            :aria-label="t('settings.alerts.filterServiceAria')"
            :teleport="false"
            data-testid="delivery-service-filter"
            @update:model-value="$emit('update:serviceFilter', $event)"
          />
        </div>
        <div v-if="ruleFilterOptions.length > 1 || ruleFilter" class="delivery-filter">
          <span>{{ t('settings.alerts.filterRuleAria') }}</span>
          <BaseSelect
            :model-value="ruleFilter"
            :options="ruleFilterOptions"
            :aria-label="t('settings.alerts.filterRuleAria')"
            :teleport="false"
            data-testid="delivery-rule-filter"
            @update:model-value="$emit('update:ruleFilter', $event)"
          />
        </div>
        <div class="delivery-filter">
          <span>{{ t('settings.alerts.filterChannelAria') }}</span>
          <BaseSelect
            :model-value="channelFilter"
            :options="channelFilterOptions"
            :aria-label="t('settings.alerts.filterChannelAria')"
            :teleport="false"
            data-testid="delivery-channel-filter"
            @update:model-value="$emit('update:channelFilter', $event)"
          />
        </div>
        <div class="delivery-filter">
          <span>{{ t('settings.alerts.filterEventAria') }}</span>
          <BaseSelect
            :model-value="eventFilter"
            :options="eventFilterOptions"
            :aria-label="t('settings.alerts.filterEventAria')"
            :teleport="false"
            data-testid="delivery-event-filter"
            @update:model-value="$emit('update:eventFilter', $event)"
          />
        </div>
      </template>
      <template #more>
        <ListMoreMenu :items="moreItems" @select="onMoreSelect" />
      </template>
    </FilterToolbar>

    <!-- The line keeps its height, so refreshing never moves the list. -->
    <div class="delivery-progress">
      <span v-if="deliveries.length && !error">
        {{ showTotal ? t('settings.alerts.deliveryTotal', { count: total }) : t('settings.alerts.deliveryCountShown', { count: deliveries.length }) }}
      </span>
      <span :class="{ 'delivery-progress--busy': refreshing }" role="status" data-testid="delivery-refresh-status">{{ refreshStatus }}</span>
    </div>

    <ErrorState
      v-if="error"
      compact
      :title="t('settings.alerts.errorLoadDeliveries')"
      :message="error"
      :retrying="loading"
      @retry="$emit('refresh')"
    />
    <SkeletonList
      v-if="loading && !deliveries.length"
      variant="rows"
      :count="3"
      :label="t('settings.alerts.loadingDeliveries')"
    />
    <div v-else-if="!error && !deliveries.length" class="delivery-empty" data-testid="deliveries-empty">
      <span>{{ hasActiveFilter ? t('settings.alerts.filteredEmptyDeliveries') : t('settings.alerts.emptyDeliveries') }}</span>
      <p v-if="!hasActiveFilter">{{ t('settings.alerts.emptyDeliveriesHint') }}</p>
      <BaseButton
        v-else
        variant="secondary"
        size="sm"
        data-testid="delivery-reset-filters-btn"
        @click="$emit('reset-filters')"
      >{{ t('settings.alerts.resetFilters') }}</BaseButton>
    </div>

    <ul v-else-if="deliveries.length" class="delivery-list" :aria-busy="loading">
      <li
        v-for="{ item, title, headline, reason, review } in rows"
        :key="item.id"
        class="alert-delivery-row"
        :class="{ 'alert-delivery-row--failed': item.status === 'failed' }"
        :data-tone="deliveryStatusTone(item.status)"
        data-testid="alert-delivery-row"
        @click="inspect($event, item)"
      >
        <div class="delivery-main" :class="{ 'delivery-main--linked': headline !== title }">
          <button
            type="button"
            class="delivery-inspect"
            aria-haspopup="dialog"
            :title="title"
            :aria-label="title"
            @click.stop="inspect($event, item)"
          >{{ headline }}</button>
          <div v-if="item.affected_services?.length" class="delivery-services" data-testid="delivery-row-services">
            <component
              :is="hasRouter ? RouterLink : 'a'"
              v-for="svc in item.affected_services.slice(0, 3)"
              :key="svc.id"
              v-bind="hasRouter ? { to: deliveryServiceLink(svc.id, item) } : { href: deliveryServiceLink(svc.id, item) }"
              class="delivery-service"
              data-testid="delivery-service-chip"
              @click.stop
            >{{ svc.name || '#' + svc.id }}</component>
            <span v-if="item.affected_services.length > 3">
              {{ t('settings.alerts.affectedServicesMore', { count: item.affected_services.length - 3 }) }}
            </span>
          </div>
          <span v-if="reason" class="delivery-reason" :title="reason" data-testid="delivery-reason">{{ reason }}</span>
          <span v-if="item.rule_name || item.rule_id" class="delivery-rule-tag" data-testid="delivery-rule-tag">
            <span class="i-ph-sliders-horizontal" aria-hidden="true"></span>
            <span>{{ item.rule_name || item.rule_id }}</span>
          </span>
        </div>
        <div class="delivery-meta">
          <span
            class="delivery-channel-chip"
            :data-channel-tone="channelChipTone(item.channel_type)"
            :title="item.channel_name || item.channel_id"
          >
            <AlertChannelIcon v-if="item.channel_type" :type="item.channel_type" />
            <span class="delivery-channel-chip__name">{{ item.channel_name || item.channel_id }}</span>
          </span>
          <time :datetime="item.created_at" :title="formatDateTime(item.created_at, locale)">
            {{ formatDeliveryTime(item.created_at, locale) }}
          </time>
        </div>
        <span class="delivery-state" :data-tone="deliveryStatusTone(item.status)">
          {{ deliveryStatusLabel(item.status, t) }}
        </span>
        <BaseButton
          v-if="review"
          class="delivery-retry"
          variant="ghost"
          size="sm"
          :title="review"
          data-testid="delivery-review-btn"
          @click.stop="inspect($event, item)"
        >{{ t('settings.alerts.deliveryInspect') }}</BaseButton>
        <BaseButton
          v-else-if="item.status === 'failed'"
          class="delivery-retry"
          :title="t('settings.alerts.deliveryRetryInfo')"
          variant="ghost"
          size="sm"
          :loading="retryingDeliveryId === item.id"
          :disabled="Boolean(retryingDeliveryId || sending || clearing)"
          :aria-label="t('settings.alerts.retryNamed', { name: item.channel_name || item.channel_id })"
          data-testid="delivery-retry-btn"
          @click.stop="$emit('retry', item)"
        >
          {{ t('settings.alerts.retryBtn') }}
        </BaseButton>
      </li>
    </ul>
    <ListPagination
      v-if="page > 1 || hasMore || total > pageSize"
      :total="effectiveTotal"
      :page-size="pageSize"
      :page="page"
      :busy="loading || clearing"
      test-prefix="delivery"
      data-testid="delivery-pagination"
      @update:page="changePage"
    />
  </section>
</template>

<script setup>
import { computed, inject, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import {
  BaseSegmented,
  BaseButton,
  BaseSelect,
  ErrorState,
  FilterToolbar,
  SkeletonList
} from '../base'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import ListPagination from '../common/ListPagination.vue'
import { channelChipTone } from './alertRouting.js'
import AlertChannelIcon from './AlertChannelIcon.vue'
import { deliveryServiceLink } from '../service/detail/serviceContext.js'
import {
  TIME_RANGE_PRESETS,
  deliveryMessage,
  deliveryStatusLabel,
  deliveryStatusTone,
  deliveryTitle,
  eventLabel,
  formatDateTime,
  formatDeliveryTime
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  sending: Boolean,
  muted: Boolean,
  disabledChannels: { type: Set, default: () => new Set() },
  deliveries: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  clearing: { type: Boolean, default: false },
  error: { type: String, default: '' },
  retryingDeliveryId: { type: [String, Number], default: '' },
  searchQuery: { type: String, default: '' },
  timeRange: { type: String, default: '' },
  statusFilter: { type: String, default: '' },
  channelFilter: { type: String, default: '' },
  ruleFilter: { type: String, default: '' },
  eventFilter: { type: String, default: '' },
  serviceFilter: { type: String, default: '' },
  channelFilterOptions: { type: Array, default: () => [] },
  ruleFilterOptions: { type: Array, default: () => [] },
  eventFilterOptions: { type: Array, default: () => [] },
  serviceFilterOptions: { type: Array, default: () => [] },
  hasActiveFilter: { type: Boolean, default: false },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 50 },
  total: { type: Number, default: 0 },
  hasMore: { type: Boolean, default: false }
})

const section = ref(null)
const emit = defineEmits([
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
  'update:ruleFilter',
  'update:eventFilter',
  'update:serviceFilter'
])

const { locale, t } = useI18n()
const showTotal = computed(() => props.total >= effectiveTotal.value)
const rows = computed(() => props.deliveries.map(item => {
  const title = deliveryTitle(item, t)
  const services = item.affected_services
  const name = services?.length === 1 && services[0].name
  // Keep the event button and the service link separate keyboard targets.
  const prefix = name && title.endsWith(name) ? title.slice(0, -name.length).trimEnd() : ''
  const headline = /[:：]$/.test(prefix) ? prefix : title
  let reason = ''
  let review = ''
  if (item.status === 'failed') {
    if (props.disabledChannels.has(item.channel_id)) review = t('settings.alerts.deliveryDisabled')
    else if (props.muted) review = t('settings.alerts.deliveryRetryMuted')
    reason = deliveryMessage(item, item.error_message) || review
  } else if (item.status === 'suppressed') {
    const note = deliveryMessage(item, item.summary).trim().split('\n').at(-1)
    reason = note && note !== title ? note : t('settings.alerts.deliveryNoAttempt')
  }
  return { item, title, headline, reason, review }
}))
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')

// Refreshing from the menu shows its progress and result above the list.
const refreshRequested = ref(false)
const refreshed = ref(false)
let refreshedTimer
const refreshing = computed(() => props.loading && (refreshRequested.value || props.deliveries.length > 0))
const refreshStatus = computed(() => {
  if (refreshing.value) return t('settings.alerts.refreshingHistory')
  return refreshed.value ? t('settings.alerts.historyRefreshed') : ''
})

watch(() => props.loading, (loading) => {
  clearTimeout(refreshedTimer)
  refreshed.value = false
  if (loading || !refreshRequested.value) return
  refreshRequested.value = false
  if (props.error) return
  refreshed.value = true
  refreshedTimer = setTimeout(() => { refreshed.value = false }, 4000)
})
onBeforeUnmount(() => clearTimeout(refreshedTimer))

function onMoreSelect(id) {
  if (id === 'refresh') refreshRequested.value = true
  emit(id)
}

const moreItems = computed(() => [
  {
    id: 'refresh',
    label: t('common.refresh'),
    icon: 'i-ph-arrow-clockwise',
    disabled: props.loading || props.clearing
  },
  {
    id: 'clear',
    label: t('settings.alerts.clearHistoryBtn'),
    icon: 'i-ph-trash',
    danger: true,
    disabled: props.loading || props.clearing || props.sending || Boolean(props.retryingDeliveryId) || !props.total
  }
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('common.allStatus') },
  { value: 'sent', label: t('common.succeeded') },
  { value: 'failed', label: t('common.failed') },
  { value: 'suppressed', label: t('settings.alerts.statusSuppressed') }
])

const timeRangeOptions = computed(() =>
  TIME_RANGE_PRESETS.map((preset) => ({
    value: preset.value,
    label: t(`settings.alerts.${preset.key}`)
  }))
)

const activeFilterChips = computed(() => {
  const chips = []
  if (props.timeRange) {
    const preset = TIME_RANGE_PRESETS.find((item) => item.value === props.timeRange)
    if (preset) {
      chips.push({ key: 'range', label: t('settings.alerts.filterChipRange', { value: t(`settings.alerts.${preset.key}`) }) })
    }
  }
  if (props.channelFilter) {
    const opt = props.channelFilterOptions.find((item) => item.value === props.channelFilter)
    chips.push({ key: 'channel', label: t('settings.alerts.filterChipChannel', { value: opt?.label || props.channelFilter }) })
  }
  if (props.ruleFilter) {
    const opt = props.ruleFilterOptions.find((item) => item.value === props.ruleFilter)
    chips.push({ key: 'rule', label: t('settings.alerts.filterChipRule', { value: opt?.label || props.ruleFilter }) })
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

const effectiveTotal = computed(() => Math.max(
  props.total,
  Math.max(0, props.page - 1) * props.pageSize + props.deliveries.length,
  props.hasMore ? props.page * props.pageSize + 1 : 0
))

function inspect(event, item) {
  const selection = window.getSelection?.()
  if (event.detail && selection && !selection.isCollapsed && event.currentTarget.contains(selection.anchorNode)) return
  emit('inspect', item)
}

function changePage(page) {
  section.value?.scrollIntoView?.({ block: 'start' })
  emit('page-change', page)
}
</script>

<style scoped>
.delivery-history {
  display: grid;
  gap: var(--space-3);
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  scroll-margin-top: 4.5rem;
}

.delivery-progress {
  position: relative;
  box-sizing: border-box;
  min-height: 1.75rem;
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0 var(--space-2);
  margin-block: calc(-1 * var(--space-2));
  padding-top: var(--space-1);
  overflow: hidden;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.25rem;
}
.delivery-progress--busy::after {
  content: '';
  position: absolute;
  inset: auto auto 0 0;
  width: 30%;
  height: 2px;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  animation: delivery-progress 1.1s ease-in-out infinite;
}
@keyframes delivery-progress { from { left: -30%; } to { left: 100%; } }
@media (prefers-reduced-motion: reduce) {
  .delivery-progress--busy::after { width: 100%; animation: none; }
}

.delivery-filter {
  min-width: 0;
  display: grid;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.delivery-empty {
  padding: var(--space-7) var(--space-4);
  display: grid;
  justify-items: center;
  gap: var(--space-2);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-align: center;
}

.delivery-empty p { color: var(--color-text-tertiary); margin: 0; }
.delivery-list {
  container: deliveries / inline-size;
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
}

.alert-delivery-row {
  position: relative;
  display: grid;
  box-sizing: border-box;
  grid-template-columns: minmax(0, 1fr) minmax(9rem, 25%) minmax(4.5rem, auto) 5.75rem;
  grid-template-areas: "main meta state retry";
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-3) var(--space-4) var(--space-3) calc(var(--space-4) + 2.5px);
  min-height: 3.5rem;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  cursor: pointer;
  line-height: 1.5;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.alert-delivery-row::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 2.5px;
  background: transparent;
  pointer-events: none;
}

.alert-delivery-row[data-tone="danger"] {
  background: var(--color-danger-50);
}

.alert-delivery-row[data-tone="danger"]::before {
  background: var(--color-danger-solid);
}

.alert-delivery-row[data-tone="warning"]::before {
  background: var(--color-warning-solid);
}

.alert-delivery-row + .alert-delivery-row { border-top: 1px solid var(--color-border-subtle); }
.alert-delivery-row:hover {
  background: var(--color-bg-subtle);
}
.alert-delivery-row[data-tone="danger"]:hover {
  background: var(--color-danger-soft);
}
.delivery-reason {
  flex: 1 0 100%;
  min-width: 0;
  max-width: 100%;
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.alert-delivery-row--failed .delivery-reason { color: var(--color-danger-text); }
.delivery-rule-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: fit-content;
  max-width: 100%;
  padding: 1px var(--space-2);
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  box-sizing: border-box;
  white-space: normal;
  overflow-wrap: anywhere;
}
.delivery-rule-tag > span:first-child { flex-shrink: 0; }
.delivery-state {
  grid-area: state;
  justify-self: end;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  min-height: 1.375rem;
  padding: 0.0625rem 0.5625rem 0.0625rem 0.4375rem;
  border-radius: var(--radius-full);
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.2;
  white-space: nowrap;
}
.delivery-state::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
  background: var(--color-text-muted);
}
.delivery-state[data-tone="success"] {
  padding-inline: 0.125rem;
  color: var(--color-text-secondary);
}
.delivery-state[data-tone="success"]::before {
  background: var(--color-success-solid);
}
.delivery-state[data-tone="danger"] {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}
.delivery-state[data-tone="danger"]::before {
  background: var(--color-danger-solid);
}
.delivery-state[data-tone="warning"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}
.delivery-state[data-tone="warning"]::before {
  background: var(--color-warning-solid);
}
.delivery-main, .delivery-meta { min-width: 0; display: grid; gap: var(--space-1); }
.delivery-main { grid-area: main; grid-template-columns: minmax(0, 1fr); }
.delivery-main--linked { display: flex; align-items: baseline; flex-wrap: wrap; }
.delivery-main--linked .delivery-services { max-width: 100%; font-size: inherit; }
.delivery-main--linked .delivery-service { color: var(--color-primary); }
.delivery-meta { grid-area: meta; grid-template-columns: minmax(0, 1fr); color: var(--color-text-secondary); font-size: var(--text-xs); justify-items: start; }
.delivery-channel-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 1px var(--space-2);
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}
.delivery-channel-chip[data-channel-tone] {
  border-color: var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}
.delivery-channel-chip__name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.delivery-meta time { font-size: var(--text-xs); font-variant-numeric: tabular-nums; color: var(--color-text-tertiary); }
.delivery-inspect {
  margin: 0;
  padding: 0;
  background: none;
  border: 0;
  color: inherit;
  font: inherit;
  text-align: left;
  font-weight: var(--font-medium);
  cursor: pointer;
  width: fit-content;
  max-width: 100%;
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.delivery-inspect:focus-visible, .delivery-service:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}
.delivery-inspect:hover { color: var(--color-primary); }

.delivery-services {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  align-items: center;
  min-width: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.delivery-service {
  display: inline-block;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  max-width: 100%;
  color: var(--color-text-secondary);
  text-decoration: none;
}
.delivery-service:hover { color: var(--color-primary); text-decoration: underline; }
.delivery-retry { grid-area: retry; justify-self: end; margin-inline-end: calc(-1 * var(--space-2-5)); color: var(--color-primary); white-space: nowrap; }

@container deliveries (width > 42rem) {
  .alert-delivery-row:not(.alert-delivery-row--failed) .delivery-state { grid-column: state-start / -1; }
}

@container deliveries (max-width: 42rem) {
  .alert-delivery-row {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: "main state" "meta retry";
    align-items: start;
    gap: var(--space-1-5) var(--space-2);
    padding: var(--space-3) var(--space-3-5);
  }
  .delivery-state { line-height: 1.75; }
  .delivery-meta { font-size: var(--text-xs); gap: 2px; align-self: center; }
  .delivery-retry { min-height: 2.25rem; padding-inline: var(--space-1); margin-inline-end: calc(-1 * var(--space-1)); }
  .alert-delivery-row:not(.alert-delivery-row--failed) .delivery-meta {
    grid-column: 1 / -1;
    grid-template-columns: minmax(0, 1fr) auto;
    column-gap: var(--space-3);
  }
  .delivery-services { gap: var(--space-1) var(--space-2); }
  .delivery-meta, .delivery-service { color: var(--color-text-muted); }
}

@media (max-width: 850px) {
  .delivery-status { order: 3; flex: 1 1 100%; }
  .delivery-status :deep(.base-segmented__item) { flex: 1 1 auto; }
  .delivery-history :deep(.filter-toolbar__bar .filter-toolbar__search) { flex: 1 1 6rem; max-width: none; }
}

@media (max-width: 420px) {
  .delivery-status :deep(.base-segmented__item) { padding-inline: var(--space-1); font-size: var(--text-xs); }
}
</style>
