<template>
  <div class="settings-alerts" :class="{ 'settings-alerts--standalone': !embedded }">
    <PageHeader
      :title="t(embedded ? 'settings.alerts.title' : 'settings.alerts.pageTitle')"
      :heading-tag="embedded ? 'h2' : 'h1'"
      compact
      inline-actions
    >
      <template #actions>
        <BaseButton
          v-if="!embedded"
          variant="ghost"
          class="alerts-refresh"
          :title="t('common.refresh')"
          :aria-label="t('common.refresh')"
          :loading="refreshingAll"
          :disabled="isAnyBusy || Boolean(togglingRuleIds.size || togglingChannelIds.size) || loadingRules || loadingChannels || loadingDeliveries"
          data-testid="alert-refresh-all"
          @click="refreshAll"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton
          v-if="!muteState.active"
          variant="ghost"
          :disabled="loadingMute || Boolean(muteLoadError)"
          class="alerts-mute"
          :aria-label="t('settings.alerts.muteBtn')"
          :title="t('settings.alerts.muteBtn')"
          data-testid="alert-mute-btn"
          @click="openMuteDialog"
        >
          <span class="i-ph-bell-slash" aria-hidden="true"></span>
          <span class="alerts-mute-label">{{ t('settings.alerts.muteBtn') }}</span>
        </BaseButton>
        <BaseButton
          variant="primary"
          class="alerts-create"
          :aria-label="primaryActionLabel"
          :title="primaryActionLabel"
          :data-action="primaryActionKind"
          data-testid="alert-create-btn"
          @click="handlePrimaryAction"
        >
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span class="alerts-action-label">{{ primaryActionLabel }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <AlertSummaryStrip
      v-if="!embedded"
      :active="activeMetric"
      :enabled-rules-count="rulesKnown ? enabledRulesCount : null"
      :total-rules-count="rules.length"
      :firing-count="firingKnown ? firingRulesTotal : null"
      :failed-24h-count="failed24hCount"
      :enabled-channels-count="channelsReady && !channelsError ? enabledChannelsCount : null"
      :total-channels-count="channels.length"
      :rules-loading="loadingRules"
      :channels-loading="loadingChannels"
      :failures-loading="loadingFailures || (loadingDeliveries && failed24hCount == null)"
      :failures-error="failuresError || (Boolean(deliveriesError) && failed24hCount == null)"
      :service-id="deliveryServiceFilter"
      @select-rules="focusRulesView('enabled')"
      @select-firing="focusRulesView('firing')"
      @select-failed="focusFailedDeliveries"
      @retry-failed="refreshFailures"
      @select-channels="focusEnabledChannels"
    />

    <AlertIncidents
      v-if="!embedded && activeView === 'rules' && (rules.length || recentService)"
      :rules="rules"
      :recent-service="recentService"
      :incident-time="incidentTime"
      :known="firingKnown"
      :loading="loadingRules"
      :updated-at="rulesUpdatedAt"
      :error="rulesError"
      @retry="loadRules"
      @history="showRuleDeliveries"
      @inspect="openDeliveryDetail"
    />

    <BaseCallout v-if="muteLoadError" tone="warning" compact live data-testid="alerts-mute-error">
      {{ t('settings.alerts.muteUnavailable') }}
      <template #actions>
        <BaseButton size="sm" variant="secondary" :loading="loadingMute" @click="loadMute">
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <div
      v-if="muteState.active"
      class="alerts-mute-banner"
      role="status"
      data-testid="alert-mute-banner"
    >
      <div class="alerts-mute-banner__meta">
        <span class="i-ph-bell-slash" aria-hidden="true"></span>
        <time :datetime="muteState.muted_until" :title="t('settings.alerts.muteRemaining', { duration: muteRemainingText })">
          {{ t('settings.alerts.muteBannerUntil', { until: formatDeliveryTime(muteState.muted_until, locale) }) }}
        </time>
        <span class="alerts-mute-banner__remaining">{{ t('settings.alerts.muteRemaining', { duration: muteRemainingText }) }}</span>
        <span v-if="muteState.reason" class="alerts-mute-banner__reason">{{ muteState.reason }}</span>
      </div>
      <div class="alerts-mute-banner__actions">
        <BaseButton variant="ghost" size="sm" data-testid="alert-mute-btn" :disabled="unmuting" @click="openMuteDialog">
          {{ t('settings.alerts.muteAdjustBtn') }}
        </BaseButton>
        <BaseButton
          variant="secondary"
          size="sm"
          :loading="unmuting"
          data-testid="alert-unmute-btn"
          @click="handleUnmute"
        >
          {{ unmuting ? t('settings.alerts.unmutingBtn') : t('settings.alerts.unmuteBtn') }}
        </BaseButton>
      </div>
    </div>

    <BaseTabs
      v-model="activeView"
      :tabs="viewOptions"
      :aria-label="t('settings.alerts.viewSwitcherAria')"
      :page-navigation="!embedded"
      data-testid="alerts-view-switcher"
    />

    <BaseCallout
      v-if="feedbackBanner"
      class="alerts-feedback"
      :tone="feedbackBanner.ok ? 'success' : 'danger'"
      compact
      live
      dismissible
      data-testid="alert-feedback"
      @dismiss="feedbackBanner = null"
    >
      {{ feedbackBanner.message }}
    </BaseCallout>

    <div
      :id="'tab-panel-' + activeView"
      class="alerts-content"
      role="tabpanel"
      :aria-label="viewOptions.find(view => view.id === activeView)?.label"
    >
      <ErrorState
        v-if="channelsError"
        compact
        :title="t('settings.alerts.loadErrorTitle')"
        :message="channelsError"
        :retrying="loadingChannels"
        data-testid="alerts-error"
        @retry="loadChannels"
      />

      <AlertRulesPanel
        v-if="activeView === 'rules'"
        :rules="rules"
        :channels="channels"
        :channels-ready="channelsReady"
        :loading="loadingRules"
        :error="embedded || !rules.length ? rulesError : ''"
        :search-query="ruleSearch"
        :status-filter="ruleStatusFilter"
        :severity-filter="ruleSeverityFilter"
        :channel-filter="ruleChannel"
        :unserved="routingKnown ? routing.unserved : null"
        :toggling-ids="togglingRuleIds"
        :testing-rule-id="testingRuleId"
        :highlighted-rule-id="highlightedRuleId"
        :busy="isAnyBusy"
        @retry="loadRules"
        @create-from-template="openCreateRule"
        @add-channel="openCreateChannelFromRules"
        @edit="openEditRule"
        @clone="openCloneRule"
        @delete="confirmDeleteRule"
        @toggle="handleToggleRule"
        @test="handleTestRule"
        @view-deliveries="showRuleDeliveries"
        @edit-channel="openEdit"
        @clear-channel="ruleChannel = null"
        @reset-filters="resetRuleFilters"
        @update:search-query="ruleSearch = $event"
        @update:status-filter="ruleStatusFilter = $event"
        @update:severity-filter="ruleSeverityFilter = $event"
      />

      <section
        v-if="activeView === 'channels' && (!channelsError || channels.length)"
        class="alerts-channels"
        data-testid="alert-channels-section"
        :aria-label="t('settings.alerts.channelsTitle')"
      >
        <FilterToolbar
          v-if="channels.length"
          class="channel-tools"
          :search="channelSearch"
          :search-placeholder="t('settings.alerts.searchChannel')"
          :search-label="t('settings.alerts.searchChannel')"
          :segments="channelStatuses"
          :segment="channelStatus"
          :segment-label="t('settings.alerts.channelStatus')"
          data-testid="alert-channel-search"
          @update:search="channelSearch = $event"
          @update:segment="channelStatus = $event"
        />
        <SkeletonList
          v-if="loadingChannels && !channels.length"
          variant="rows"
          :count="3"
          :label="t('settings.alerts.loadingChannels')"
          data-testid="alerts-loading"
        />
        <div v-else-if="!channels.length" class="alerts-onboarding" data-testid="alerts-empty">
          <component :is="embedded ? 'h3' : 'h2'">{{ t('settings.alerts.emptyStartersTitle') }}</component>
          <p>{{ t('settings.alerts.emptyDesc') }}</p>
          <div class="alerts-starters">
            <button
              v-for="starter in emptyStarters"
              :key="starter.type"
              type="button"
              class="alerts-starter-card"
              data-testid="alert-empty-starter"
              :data-channel-type="starter.type"
              @click="openCreate(starter.type)"
            >
              <span class="alerts-starter-card__icon"><AlertChannelIcon :type="starter.type" /></span>
              <strong>{{ starter.title }}</strong>
              <span class="i-ph-caret-right" aria-hidden="true"></span>
              <span class="alerts-starter-card__desc">{{ starter.desc }}</span>
            </button>
          </div>
        </div>
        <div v-else-if="!visibleChannels.length" class="alerts-no-matches">
          <span>{{ t('settings.alerts.noMatchingChannels') }}</span>
          <BaseButton size="sm" variant="secondary" @click="resetChannelFilters">{{ t('settings.alerts.rules.resetSearch') }}</BaseButton>
        </div>
        <ul v-else class="alerts-channels__list" role="list" :aria-busy="loadingChannels">
          <AlertChannelCard
            v-for="channel in visibleChannels"
            :key="channel.id"
            :channel="channel"
            :failed-delivery="lastFailure(channel)"
            :rule-count="routingKnown ? (routing.linked.get(channel.id)?.rules.length || 0) : null"
            :managed-bots="managedBots"
            :toggling="togglingChannelIds.has(channel.id)"
            :testing="testingChannelId === channel.id"
            :busy="isAnyBusy"
            @toggle="requestChannelToggle"
            @rules="showChannelRules"
            @test="handleTest"
            @edit="openEdit"
            @clone="openClone"
            @delete="confirmDelete"
            @history="showChannelHistory"
            @inspect="openDeliveryDetail"
          />
        </ul>
      </section>

      <AlertDeliveryPanel
        v-if="activeView === 'deliveries'"
        :incident-time="incidentTime"
        :sending="Boolean(testingChannelId || testingRuleId)"
        :deliveries="filteredDeliveries"
        :loading="loadingDeliveries"
        :clearing="clearingDeliveries"
        :error="deliveriesError"
        :retrying-delivery-id="retryingDeliveryId"
        :muted="muteState.active"
        :disabled-channels="disabledChannelIds"
        :search-query="deliverySearch"
        :time-range="deliveryTimeRange"
        :status-filter="deliveryStatusFilter"
        :channel-filter="deliveryChannelFilter"
        :rule-filter="deliveryRuleFilter"
        :event-filter="deliveryEventFilter"
        :service-filter="deliveryServiceFilter"
        :channel-filter-options="channelFilterOptions"
        :rule-filter-options="ruleFilterOptions"
        :event-filter-options="eventFilterOptions"
        :service-filter-options="serviceFilterOptions"
        :has-active-filter="hasActiveDeliveryFilter"
        :page="deliveryPage"
        :page-size="deliveryPageSize"
        :total="deliveryTotal"
        :has-more="deliveryHasMore"
        @refresh="loadDeliveries(deliveriesError ? retryPage : deliveryPage, true)"
        @clear="openClearConfirm"
        @inspect="openDeliveryDetail"
        @retry="handleRetryDelivery"
        @reset-filters="resetDeliveryFilters"
        @remove-chip="handleRemoveFilterChip"
        @page-change="handlePageChange"
        @update:search-query="handleSearchChange"
        @update:time-range="handleTimeRangeChange"
        @update:status-filter="selectStatusFilter"
        @update:channel-filter="handleChannelFilterChange"
        @update:rule-filter="handleRuleFilterChange"
        @update:event-filter="handleEventFilterChange"
        @update:service-filter="handleServiceFilterChange"
      />
    </div>

    <!-- Alert Rule Create / Edit / Clone Drawer -->
    <AlertRuleDrawer
      v-model="showRuleDrawer"
      :resume-draft="resumeDraft"
      :loading-channels="loadingChannels"
      :channel-error="channelsError"
      @retry-channels="loadChannels"
      :editing-rule="editingRule"
      :cloning-from="cloningRuleFrom"
      :initial-template="createInitialTemplate"
      :channels="channels"
      :channels-ready="channelsReady"
      :saving="savingRule"
      :server-error="ruleFormError"
      @submit="submitRuleForm"
      @clear-error="ruleFormError = ''"
      @request-create-channel="handleCreateChannelFromRuleDrawer"
    />

    <!-- Channel Create / Edit / Clone Drawer -->
    <AlertChannelDrawer
      v-model="showDrawer"
      :from-rule="Boolean(pendingRule)"
      :editing-channel="editingChannel"
      :cloning-from="cloningFrom"
      :initial-type="createInitialType"
      :managed-bots="managedBots"
      :loading-bots="loadingBots"
      :bots-error="botsError"
      :saving="saving"
      :server-error="formError"
      @submit="submitChannelForm"
      @clear-error="formError = ''"
      @reload-bots="loadManagedBots"
    />

    <!-- Global Mute Dialog -->
    <AlertMuteDialog
      v-model="showMuteDialog"
      :current-mute="muteState"
      :saving="savingMute"
      :error="muteError"
      @submit="submitMute"
    />

    <!-- Delivery Detail Inspector Drawer -->
    <AlertDeliveryDetailDrawer
      :delivery="inspectingDelivery"
      :incident-time="incidentTime"
      :items="activeView === 'deliveries' ? deliveries : []"
      :muted="muteState.active"
      @inspect="openDeliveryDetail"
      :channels="channels"
      :rules="rules"
      :retrying="Boolean(inspectingDelivery && retryingDeliveryId === inspectingDelivery.id)"
      @close="closeDeliveryDetail"
      @retry="handleRetryDelivery"
      @edit-channel="handleEditChannelFromDetail"
      @edit-rule="handleEditRuleFromDetail"
      :busy="isAnyBusy"
      :retry-error="detailRetryError"
    />

    <ConfirmDialog
      :model-value="Boolean(disablingChannel)"
      :title="t('settings.alerts.impactDisable', { name: disablingChannel?.name })"
      :confirm-text="t('settings.alerts.disableConfirm')"
      data-test="disable-channel-confirm"
      tone="warning"
      @cancel="disablingChannel = null"
      @confirm="disableChannel"
    >
      <ChannelImpact :impact="routing.linked.get(disablingChannel?.id)" :unknown="!routingKnown" />
    </ConfirmDialog>

    <!-- Delete Channel Confirm -->
    <DeleteConfirmDialog
      :show="!!deletingChannel"
      :title="t('settings.alerts.deleteTitle')"
      :message="t('settings.alerts.deleteMessage')"
      :name="deletingChannel?.name"
      :confirm-text="t('settings.alerts.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="executeDelete"
      @cancel="cancelDelete"
    >
      <template #details>
        <ChannelImpact :impact="routing.linked.get(deletingChannel?.id)" :unknown="!routingKnown" />
      </template>
    </DeleteConfirmDialog>

    <!-- Delete Rule Confirm -->
    <DeleteConfirmDialog
      :show="!!deletingRule"
      :title="t('settings.alerts.rules.deleteTitle')"
      :message="t('settings.alerts.rules.deleteMessage')"
      :name="deletingRule?.name"
      :confirm-text="t('settings.alerts.rules.deleteConfirm')"
      :loading="deletingRuleBusy"
      :error="deleteRuleError"
      @confirm="executeDeleteRule"
      @cancel="cancelDeleteRule"
    />

    <!-- Clear Delivery History Confirm -->
    <ConfirmDialog
      v-model="showClearConfirm"
      :title="t('settings.alerts.clearHistoryTitle')"
      :message="t('settings.alerts.clearHistoryMessage')"
      :confirm-text="t('settings.alerts.clearHistoryConfirm')"
      tone="danger"
      :loading="clearingDeliveries"
      :error="clearDeliveriesError"
      data-test="clear-deliveries-confirm"
      @confirm="executeClearDeliveries"
      @cancel="cancelClearDeliveries"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  ALERT_DELIVERY_EVENT_TYPES,
  clearAlertDeliveries,
  clearAlertMute,
  createAlertChannel,
  createAlertRule,
  deleteAlertChannel,
  deleteAlertRule,
  extractDeliveriesPage,
  fetchAlertChannels,
  fetchAlertDeliveries,
  fetchAlertMute,
  fetchAlertRules,
  normalizeAlertMute,
  retryAlertDelivery,
  testAlertChannel,
  testAlertRule,
  updateAlertChannel,
  updateAlertMute,
  updateAlertRule
} from '../../api/alerts'
import { fetchTelegramBots } from '../../api/telegram'
import {
  BaseButton,
  BaseCallout,
  BaseTabs,
  ConfirmDialog,
  ErrorState,
  PageHeader,
  SkeletonList
} from '../base'
import FilterToolbar from '../base/FilterToolbar.vue'
import { indexAlertRouting } from '../alerts/alertRouting.js'
import ChannelImpact from '../alerts/ChannelImpact.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import AlertChannelCard from '../alerts/AlertChannelCard.vue'
import AlertChannelDrawer from '../alerts/AlertChannelDrawer.vue'
import AlertChannelIcon from '../alerts/AlertChannelIcon.vue'
import AlertDeliveryDetailDrawer from '../alerts/AlertDeliveryDetailDrawer.vue'
import AlertDeliveryPanel from '../alerts/AlertDeliveryPanel.vue'
import AlertMuteDialog from '../alerts/AlertMuteDialog.vue'
import AlertRuleDrawer from '../alerts/AlertRuleDrawer.vue'
import AlertRulesPanel from '../alerts/AlertRulesPanel.vue'
import { useDeliveryFailures } from '../alerts/useDeliveryFailures.js'
import { incidentTimestamp } from '../alerts/incidentLinks.js'
import AlertSummaryStrip from '../alerts/AlertSummaryStrip.vue'
import AlertIncidents from '../alerts/AlertIncidents.vue'
import {
  buildRuleTogglePayload,
  buildSafeTogglePayload,
  channelTargetSummary,
  channelTypeLabel,
  computeTimeRangeBounds,
  deliveryMessage,
  redactDeliveryText,
  eventLabel,
  formatDeliveryTime,
  formatRemainingDuration,
  normalizeDeliveryFilters,
  normalizeServiceId,
  normalizeViewMode
} from '../alerts/alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  embedded: { type: Boolean, default: true },
  initialServiceId: { type: [String, Number], default: '' },
  initialView: { type: String, default: '' },
  initialRuleId: { type: String, default: '' },
  initialHistory: { type: Object, default: () => ({}) },
  incidentTime: { type: Object, default: () => ({}) },
  initialCreateRule: { type: Boolean, default: false }
})

const emit = defineEmits(['update:serviceFilter', 'update:ruleFilter', 'update:history', 'update:view', 'consume:create'])

const { locale, t } = useI18n()
const deliveryEventTypes = ALERT_DELIVERY_EVENT_TYPES

const requestedView = ref(normalizeViewMode(props.initialView))

// Rules state
const rules = ref([])
const rulesUpdatedAt = ref('')
const loadingRules = ref(false)
const rulesError = ref('')
const ruleSearch = ref('')
const ruleStatusFilter = ref('')
const ruleSeverityFilter = ref('')
const ruleChannel = ref(null)
const togglingRuleIds = ref(new Set())
const testingRuleId = ref('')
const initialEffectiveView =
  normalizeViewMode(props.initialView) ||
  (normalizeServiceId(props.initialServiceId) ? 'deliveries' : (props.embedded ? 'channels' : 'rules'))
const highlightedRuleId = ref(initialEffectiveView === 'rules' ? String(props.initialRuleId || '').trim() : '')
const consumedDeepLinkRuleId = ref('')

const showRuleDrawer = ref(false)
const editingRule = ref(null)
const cloningRuleFrom = ref(null)
const createInitialTemplate = ref('')
const savingRule = ref(false)
const ruleFormError = ref('')
const pendingRule = ref(null)
const resumeDraft = ref(null)

const deletingRule = ref(null)
const deletingRuleBusy = ref(false)
const deleteRuleError = ref('')

// Channels state
const channelsReady = ref(false)
const channels = ref([])
const channelSearch = ref('')
const channelStatus = ref('')
const disablingChannel = ref(null)
const channelStatuses = computed(() => [
  { value: '', label: t('common.all'), count: channels.value.length },
  { value: 'enabled', label: t('settings.alerts.rules.filterStatusEnabled'), count: enabledChannelsCount.value },
  { value: 'failed', label: t('settings.alerts.lastFailed'), title: t('settings.alerts.channelFailureTip'),
    count: channels.value.filter(channel => channel.last_delivery?.status === 'failed').length },
  { value: 'disabled', label: t('settings.alerts.rules.filterStatusDisabled'), count: channels.value.length - enabledChannelsCount.value }
])
const routing = computed(() => indexAlertRouting(rules.value, channels.value))
const routingKnown = computed(() => Boolean(rulesKnown.value && channelsReady.value && !channelsError.value))
const visibleChannels = computed(() => {
  const term = channelSearch.value.trim().toLowerCase()
  const list = channels.value.filter(channel => {
    if (channelStatus.value === 'enabled') return channel.enabled
    if (channelStatus.value === 'disabled') return !channel.enabled
    if (channelStatus.value === 'failed') return channel.last_delivery?.status === 'failed'
    return true
  })
  if (!term) return list
  return list.filter(channel => [
    channel.id,
    channel.name,
    channel.type,
    channelTypeLabel(channel.type, t),
    channelTargetSummary(channel, t, managedBots.value),
    ...(channel.events || []).map(id => eventLabel(id, t))
  ].some(value => String(value || '').toLowerCase().includes(term)))
})
const managedBots = ref([])
const loadingBots = ref(false)
const botsError = ref(false)
const loadingChannels = ref(false)
const channelsError = ref('')
const togglingChannelIds = ref(new Set())

// Deliveries state
const deliveries = ref([])
const loadingDeliveries = ref(false)
const deliveriesError = ref('')
const deliverySearch = ref('')
const initialFilters = initialEffectiveView === 'deliveries' ? props.initialHistory : {}
const deliveryTimeRange = ref(initialFilters.range || '')
const deliveryStatusFilter = ref(initialFilters.status || '')
const deliveryChannelFilter = ref(initialFilters.channel_id || '')
const deliveryRuleFilter = ref(
  initialEffectiveView === 'deliveries' ? String(props.initialRuleId || '').trim() : ''
)
const deliveryEventFilter = ref(initialFilters.event_type || '')
const deliveryServiceFilter = ref(normalizeServiceId(props.initialServiceId))
const deliveryPage = ref(1)
const deliveryPageSize = ref(50)
const deliveryTotal = ref(0)
const deliveryHasMore = ref(false)
const knownServiceNames = reactive({})
const knownRuleNames = reactive({})

// Global mute state
const loadingMute = ref(false)
const muteLoadError = ref(false)
const muteState = ref(normalizeAlertMute(null))
const showMuteDialog = ref(false)
const savingMute = ref(false)
const muteError = ref('')
const unmuting = ref(false)
const nowTick = ref(Date.now())
let muteTimer = null
let searchDebounceTimer = null
let deliveriesRequestSeq = 0

function cancelPendingSearchDebounce() {
  if (searchDebounceTimer) {
    clearTimeout(searchDebounceTimer)
    searchDebounceTimer = null
  }
}

const feedbackBanner = ref(null)
watch(feedbackBanner, (feedback, _, onCleanup) => {
  if (!feedback?.ok) return
  const timer = setTimeout(() => { feedbackBanner.value = null }, 4800)
  onCleanup(() => clearTimeout(timer))
})
const testingChannelId = ref('')
const retryingDeliveryId = ref('')

const showDrawer = ref(false)
const editingChannel = ref(null)
const cloningFrom = ref(null)
const createInitialType = ref('webhook')
const saving = ref(false)
const formError = ref('')

const inspectingDelivery = ref(null)
const detailRetryError = ref('')

const deletingChannel = ref(null)
const deleting = ref(false)
const deleteError = ref('')

const showClearConfirm = ref(false)
const clearingDeliveries = ref(false)
const clearDeliveriesError = ref('')

const isAnyBusy = computed(() =>
  Boolean(testingChannelId.value || testingRuleId.value || retryingDeliveryId.value || clearingDeliveries.value)
)

function navigateToView(view, queryPatch = {}) {
  requestedView.value = view
  if (view !== 'rules') {
    highlightedRuleId.value = ''
  } else if (!queryPatch.rule_id) {
    highlightedRuleId.value = ''
    consumedDeepLinkRuleId.value = ''
  }
  const history = view === 'deliveries' ? historyFilters.value : {}
  emit('update:view', view, { ...queryPatch, ...history })
}

const activeView = computed({
  get() {
    if (requestedView.value) return requestedView.value
    if (deliveryServiceFilter.value) return 'deliveries'
    return props.embedded ? 'channels' : 'rules'
  },
  set(view) {
    const queryPatch = view === 'deliveries'
      ? { rule_id: deliveryRuleFilter.value }
      : { rule_id: '' }
    navigateToView(view, queryPatch)
  }
})

const historyFilters = computed(() => normalizeDeliveryFilters({
  status: deliveryStatusFilter.value,
  channel_id: deliveryChannelFilter.value,
  event_type: deliveryEventFilter.value,
  range: deliveryTimeRange.value
}))

watch(historyFilters, filters => {
  if (activeView.value === 'deliveries' && !props.embedded) emit('update:history', filters)
})

const viewOptions = computed(() => {
  const rulesTab = { id: 'rules', label: t('settings.alerts.viewRules') }
  const deliveriesTab = { id: 'deliveries', label: t('settings.alerts.viewDeliveries') }
  const channelsTab = { id: 'channels', label: t('settings.alerts.viewChannels') }
  return props.embedded ? [channelsTab, rulesTab, deliveriesTab] : [rulesTab, deliveriesTab, channelsTab]
})

const primaryActionKind = computed(() => {
  if (activeView.value === 'channels') return 'create-channel'
  if (activeView.value === 'deliveries' && channelsReady.value && !channels.value.length) return 'create-channel'
  return 'create-rule'
})

const primaryActionLabel = computed(() =>
  primaryActionKind.value === 'create-channel'
    ? t('settings.alerts.addChannelBtn')
    : t('settings.alerts.rules.createBtn')
)

function handlePrimaryAction() {
  if (primaryActionKind.value === 'create-channel') {
    openCreate()
  } else {
    openCreateRule('')
  }
}

// Live rule evaluations and notification delivery have separate lifetimes.
const enabledRulesCount = computed(() => rules.value.filter((r) => r.enabled).length)
const firingRulesTotal = computed(() =>
  rules.value.reduce((sum, r) => sum + (r.enabled ? Math.max(0, Number(r.firing_count) || 0) : 0), 0)
)
const disabledChannelIds = computed(() => new Set(channels.value.filter(ch => ch.enabled === false).map(ch => ch.id)))
const enabledChannelsCount = computed(() => channels.value.filter((ch) => ch.enabled).length)
const rulesKnown = computed(() => !rulesError.value && (!loadingRules.value || rules.value.length > 0))
const firingKnown = computed(() => rulesKnown.value && rules.value.every(rule =>
  !rule.enabled || Number.isSafeInteger(rule.firing_count)
))
const {
  count: failed24hCount,
  loading: loadingFailures,
  error: failuresError,
  refresh: refreshFailures,
  forQuery: failureQuery,
  setCount: setFailureCount
} = useDeliveryFailures(!props.embedded)

const activeMetric = computed(() => {
  if (activeView.value === 'rules' && !ruleChannel.value && !ruleSeverityFilter.value && !ruleSearch.value.trim()) {
    if (ruleStatusFilter.value === 'enabled') return 'rules'
    if (ruleStatusFilter.value === 'firing') return 'firing'
  }
  if (activeView.value === 'channels' && channelStatus.value === 'enabled' && !channelSearch.value.trim()) return 'channels'
  if (activeView.value === 'deliveries' && deliveryStatusFilter.value === 'failed' && deliveryTimeRange.value === '24h' &&
    !deliverySearch.value.trim() && !deliveryRuleFilter.value && !deliveryChannelFilter.value && !deliveryEventFilter.value) {
    return 'failed'
  }
  return ''
})

function focusRulesView(status) {
  const selected = activeMetric.value === (status === 'enabled' ? 'rules' : 'firing')
  resetRuleFilters()
  ruleStatusFilter.value = selected ? '' : status
  navigateToView('rules', { rule_id: '' })
}

function focusEnabledChannels() {
  channelStatus.value = activeMetric.value === 'channels' ? '' : 'enabled'
  channelSearch.value = ''
  activeView.value = 'channels'
}

function focusFailedDeliveries() {
  const selected = activeMetric.value === 'failed'
  deliveryStatusFilter.value = selected ? '' : 'failed'
  deliveryTimeRange.value = selected ? '' : '24h'
  deliveryRuleFilter.value = ''
  deliveryChannelFilter.value = ''
  deliveryEventFilter.value = ''
  deliverySearch.value = ''
  deliveryPage.value = 1
  navigateToView('deliveries', { rule_id: '' })
  loadDeliveries(1)
}

function consumeInitialCreateRule() {
  requestedView.value = 'rules'
  highlightedRuleId.value = ''
  openCreateRule('')
  emit('consume:create')
}

watch(
  [() => props.initialServiceId, () => props.initialView, () => props.initialRuleId, () => props.initialHistory],
  ([nextService, nextView, nextRuleId, filters]) => {
    const service = normalizeServiceId(nextService)
    const changedService = deliveryServiceFilter.value !== service
    deliveryServiceFilter.value = service
    const view = normalizeViewMode(nextView)
    requestedView.value = view
    const effectiveView = view || (service ? 'deliveries' : (props.embedded ? 'channels' : 'rules'))
    const id = String(nextRuleId || '').trim()

    if (effectiveView === 'deliveries') {
      highlightedRuleId.value = ''
      const history = normalizeDeliveryFilters(filters)
      const changed = Object.keys(history).some(key => historyFilters.value[key] !== history[key])
      if (changedService || changed || deliveryRuleFilter.value !== id) {
        deliveryRuleFilter.value = id
        deliveryChannelFilter.value = history.channel_id
        deliveryEventFilter.value = history.event_type
        deliveryStatusFilter.value = history.status
        deliveryTimeRange.value = history.range
        loadDeliveries(1)
      }
      return
    }

    if (changedService) loadDeliveries(1)
    if (effectiveView === 'rules') {
      highlightedRuleId.value = id
      if (!id) {
        consumedDeepLinkRuleId.value = ''
      } else if (id !== consumedDeepLinkRuleId.value) {
        tryOpenDeepLinkedRule(id)
      }
      return
    }

    highlightedRuleId.value = ''
    consumedDeepLinkRuleId.value = ''
  }
)

watch(
  () => props.initialCreateRule,
  (shouldCreate) => {
    if (shouldCreate) {
      consumeInitialCreateRule()
    }
  }
)

watch(deliveryServiceFilter, (next) => {
  emit('update:serviceFilter', normalizeServiceId(next))
})

watch(showRuleDrawer, (open) => {
  if (open) return
  resumeDraft.value = null
  if (pendingRule.value) return
  if (activeView.value === 'rules' && highlightedRuleId.value) {
    highlightedRuleId.value = ''
    consumedDeepLinkRuleId.value = ''
    emit('update:ruleFilter', '')
  }
})

watch(showDrawer, (open) => {
  if (open || !pendingRule.value) return
  const { dirty } = pendingRule.value
  pendingRule.value = null
  if (dirty || editingRule.value || cloningRuleFrom.value) restoreRuleDraft()
})

function tryOpenDeepLinkedRule(ruleId) {
  if (!ruleId || !rules.value.length) return
  const found = rules.value.find((item) => item.id === ruleId)
  if (!found) return
  consumedDeepLinkRuleId.value = ruleId
  openEditRule(found)
}

const emptyStarters = computed(() => [
  {
    type: 'webhook',
    title: t('settings.alerts.emptyStarters.webhookTitle'),
    desc: t('settings.alerts.emptyStarters.webhookDesc')
  },
  {
    type: 'telegram',
    title: t('settings.alerts.emptyStarters.telegramTitle'),
    desc: t('settings.alerts.emptyStarters.telegramDesc')
  },
  {
    type: 'smtp',
    title: t('settings.alerts.emptyStarters.smtpTitle'),
    desc: t('settings.alerts.emptyStarters.smtpDesc')
  },
  {
    type: 'bark',
    title: t('settings.alerts.emptyStarters.barkTitle'),
    desc: t('settings.alerts.emptyStarters.barkDesc')
  }
])

const muteRemainingText = computed(() => {
  if (!muteState.value.active) return ''
  let remaining = muteState.value.remaining_seconds
  if (muteState.value.muted_until) {
    const untilMs = new Date(muteState.value.muted_until).getTime()
    if (!Number.isNaN(untilMs)) {
      remaining = Math.max(0, Math.ceil((untilMs - nowTick.value) / 1000))
    }
  }
  return formatRemainingDuration(remaining, t)
})

const hasActiveDeliveryFilter = computed(() =>
  Boolean(
    deliverySearch.value.trim() ||
    deliveryTimeRange.value ||
    deliveryStatusFilter.value ||
    deliveryChannelFilter.value ||
    deliveryRuleFilter.value ||
    deliveryEventFilter.value ||
    deliveryServiceFilter.value
  )
)

const recentService = computed(() => {
  if (deliveriesError.value || hasActiveDeliveryFilter.value || deliveryPage.value !== 1) return null
  // The backend reports backend checks as events, without a durable firing
  // state. A delivery documents the event, never the current service health.
  let recent = null
  let latest = -Infinity
  for (const item of deliveries.value) {
    if (item.retry_of_delivery_id || item.affected_services?.length !== 1 ||
        !['service.backend_unhealthy', 'service.backend_recovered'].includes(item.event_type)) continue
    const at = Date.parse(incidentTimestamp(item))
    if (at > latest) {
      recent = item
      latest = at
    }
  }
  return recent
})

function recordKnownNames(list) {
  for (const item of list || []) {
    if (item?.rule_id && item?.rule_name) {
      knownRuleNames[item.rule_id] = String(item.rule_name).trim()
    }
    for (const svc of item?.affected_services || []) {
      const id = normalizeServiceId(svc?.id)
      const name = String(svc?.name || '').trim()
      if (id && name) {
        knownServiceNames[id] = name
      }
    }
  }
}

const serviceFilterOptions = computed(() => {
  const seen = new Map()
  for (const item of deliveries.value) {
    for (const svc of item.affected_services || []) {
      const id = normalizeServiceId(svc?.id)
      if (id && !seen.has(id)) {
        seen.set(id, String(svc?.name || '').trim() || knownServiceNames[id] || `#${id}`)
      }
    }
  }
  const activeId = normalizeServiceId(deliveryServiceFilter.value)
  if (activeId && !seen.has(activeId)) {
    seen.set(activeId, knownServiceNames[activeId] || `#${activeId}`)
  }
  return [
    { value: '', label: t('settings.alerts.allServicesFilter') },
    ...[...seen.entries()].map(([value, label]) => ({ value, label }))
  ]
})

const channelFilterOptions = computed(() => {
  const options = new Map()
  for (const channel of channels.value) {
    options.set(channel.id, channel.name + ' (' + channelTypeLabel(channel.type, t) + ')')
  }
  for (const item of deliveries.value) {
    if (item.channel_id && !options.has(item.channel_id)) {
      options.set(item.channel_id, item.channel_name || item.channel_id)
    }
  }
  const current = deliveryChannelFilter.value
  if (current && !options.has(current)) options.set(current, current)
  return [
    { value: '', label: t('settings.alerts.allChannels') },
    ...[...options].map(([value, label]) => ({ value, label }))
  ]
})

const ruleFilterOptions = computed(() => {
  const seen = new Map()
  for (const rule of rules.value) {
    if (rule?.id) seen.set(rule.id, rule.name || rule.id)
  }
  for (const item of deliveries.value) {
    if (item?.rule_id && !seen.has(item.rule_id)) {
      seen.set(item.rule_id, item.rule_name || knownRuleNames[item.rule_id] || item.rule_id)
    }
  }
  const activeId = String(deliveryRuleFilter.value || '').trim()
  if (activeId && !seen.has(activeId)) {
    seen.set(activeId, knownRuleNames[activeId] || activeId)
  }
  return [
    { value: '', label: t('settings.alerts.allRulesFilter') },
    ...[...seen.entries()].map(([value, label]) => ({ value, label }))
  ]
})

const eventFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.allEventsFilter') },
  ...deliveryEventTypes.map((ev) => ({
    value: ev.id,
    label: eventLabel(ev.id, t)
  })),
  { value: 'alert.test', label: t('settings.alerts.manualTest') }
])

const filteredDeliveries = computed(() => {
  const svcId = normalizeServiceId(deliveryServiceFilter.value)
  if (!svcId) return deliveries.value
  return deliveries.value.filter((item) =>
    (item.affected_services || []).some((svc) => normalizeServiceId(svc?.id) === svcId)
  )
})

function lastFailure(channel) {
  const latest = channel.last_delivery
  if (latest?.status !== 'failed' || !latest.id) return null
  return deliveries.value.find(item => item.id === latest.id && item.channel_id === channel.id) || {
    ...latest,
    channel_id: channel.id,
    channel_name: channel.name,
    channel_type: channel.type
  }
}

function showChannelHistory(channel) {
  if (!channel?.id) return
  deliveryChannelFilter.value = channel.id
  deliveryRuleFilter.value = ''
  deliverySearch.value = ''
  deliveryTimeRange.value = ''
  deliveryStatusFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryPage.value = 1
  navigateToView('deliveries', { rule_id: '' })
  loadDeliveries(1)
}

function showRuleDeliveries(rule) {
  if (!rule?.id) return
  knownRuleNames[rule.id] = rule.name || rule.id
  deliveryRuleFilter.value = rule.id
  deliveryChannelFilter.value = ''
  deliverySearch.value = ''
  deliveryTimeRange.value = ''
  deliveryStatusFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryPage.value = 1
  navigateToView('deliveries', { rule_id: rule.id })
  loadDeliveries(1)
}

function showChannelRules(channel) {
  resetRuleFilters()
  ruleChannel.value = { id: channel.id, name: channel.name }
  activeView.value = 'rules'
}

function resetChannelFilters() {
  channelStatus.value = ''
  channelSearch.value = ''
}

function resetRuleFilters() {
  ruleChannel.value = null
  ruleSearch.value = ''
  ruleStatusFilter.value = ''
  ruleSeverityFilter.value = ''
}

// Rule actions
function openCreateRule(templateId = '') {
  editingRule.value = null
  cloningRuleFrom.value = null
  createInitialTemplate.value = typeof templateId === 'string' ? templateId : ''
  ruleFormError.value = ''
  showRuleDrawer.value = true
}

function openEditRule(rule) {
  editingRule.value = rule
  cloningRuleFrom.value = null
  createInitialTemplate.value = ''
  ruleFormError.value = ''
  showRuleDrawer.value = true
}

function openCloneRule(rule) {
  editingRule.value = null
  cloningRuleFrom.value = rule
  createInitialTemplate.value = ''
  ruleFormError.value = ''
  showRuleDrawer.value = true
}

function openCreateChannelFromRules() {
  pendingRule.value = null
  openCreate('webhook')
}

function restoreRuleDraft(channelId = '') {
  resumeDraft.value = { channelId }
  showRuleDrawer.value = true
}

function handleCreateChannelFromRuleDrawer(dirty) {
  pendingRule.value = { dirty }
  showRuleDrawer.value = false
  openCreate('webhook')
}

function handleEditRuleFromDetail(rule) {
  closeDeliveryDetail()
  openEditRule(rule)
}

async function submitRuleForm(payload) {
  if (savingRule.value) return
  savingRule.value = true
  ruleFormError.value = ''
  try {
    if (editingRule.value) {
      await updateAlertRule(editingRule.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.rules.feedbackUpdated', { name: payload.name }) }
    } else {
      await createAlertRule(payload)
      resetRuleFilters()
      activeView.value = 'rules'
      feedbackBanner.value = { ok: true, message: t('settings.alerts.rules.feedbackCreated', { name: payload.name }) }
    }
    showRuleDrawer.value = false
    await loadRules()
  } catch (err) {
    ruleFormError.value = err?.message || t('settings.alerts.rules.feedbackSaveFailed')
  } finally {
    savingRule.value = false
  }
}

async function handleToggleRule(rule) {
  if (!rule?.id || togglingRuleIds.value.has(rule.id)) return
  const previousEnabled = Boolean(rule.enabled)
  const nextEnabled = !previousEnabled
  const nextSet = new Set(togglingRuleIds.value)
  nextSet.add(rule.id)
  togglingRuleIds.value = nextSet

  rule.enabled = nextEnabled
  feedbackBanner.value = null
  try {
    const payload = buildRuleTogglePayload(rule, nextEnabled)
    const updated = await updateAlertRule(rule.id, payload)
    if (updated && typeof updated === 'object') {
      const idx = rules.value.findIndex((item) => item.id === rule.id)
      if (idx >= 0) rules.value[idx] = { ...rules.value[idx], ...updated }
    }
    feedbackBanner.value = {
      ok: true,
      message: nextEnabled
        ? t('settings.alerts.rules.feedbackEnabled', { name: rule.name })
        : t('settings.alerts.rules.feedbackDisabled', { name: rule.name })
    }
  } catch (err) {
    rule.enabled = previousEnabled
    feedbackBanner.value = {
      ok: false,
      message: err?.message || t('settings.alerts.rules.feedbackToggleFailed')
    }
  } finally {
    const cleaned = new Set(togglingRuleIds.value)
    cleaned.delete(rule.id)
    togglingRuleIds.value = cleaned
  }
}

async function handleTestRule(rule) {
  if (!rule?.id || isAnyBusy.value) return
  testingRuleId.value = rule.id
  feedbackBanner.value = null
  try {
    const res = await testAlertRule(rule.id)
    const list = Array.isArray(res?.deliveries) ? res.deliveries : []
    const sent = list.filter((d) => d?.status === 'sent').length
    const failed = list.length - sent
    if (failed === 0 && sent > 0) {
      feedbackBanner.value = {
        ok: true,
        message: t('settings.alerts.rules.feedbackTestSent', { name: rule.name, count: sent })
      }
    } else if (sent > 0 && failed > 0) {
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.rules.feedbackTestPartial', { name: rule.name, sent, failed })
      }
    } else {
      const firstErr = redactDeliveryText(list.find((d) => d?.error_message)?.error_message) || t('settings.alerts.feedbackTestCheckConfig')
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.rules.feedbackTestFailed', { name: rule.name, error: firstErr })
      }
    }
    await loadDeliveries(deliveryPage.value, true)
  } catch (err) {
    feedbackBanner.value = {
      ok: false,
      message: t('settings.alerts.rules.feedbackTestFailed', {
        name: rule.name,
        error: redactDeliveryText(err?.message) || t('settings.alerts.feedbackTestError')
      })
    }
  } finally {
    testingRuleId.value = ''
  }
}

function confirmDeleteRule(rule) {
  deletingRule.value = rule
  deleteRuleError.value = ''
}

function cancelDeleteRule() {
  deletingRule.value = null
  deleteRuleError.value = ''
}

async function executeDeleteRule() {
  if (!deletingRule.value || deletingRuleBusy.value) return
  deletingRuleBusy.value = true
  deleteRuleError.value = ''
  try {
    const name = deletingRule.value.name
    const deletedId = deletingRule.value.id
    await deleteAlertRule(deletedId)
    deletingRule.value = null
    if (deliveryRuleFilter.value === deletedId) {
      deliveryRuleFilter.value = ''
      deliveryPage.value = 1
      if (activeView.value === 'deliveries') emit('update:ruleFilter', '')
    }
    feedbackBanner.value = { ok: true, message: t('settings.alerts.rules.feedbackDeleted', { name }) }
    await loadRules()
  } catch (err) {
    deleteRuleError.value = err?.message || t('settings.alerts.rules.feedbackDeleteFailed')
  } finally {
    deletingRuleBusy.value = false
  }
}

// Channel actions
function openCreate(type = 'webhook') {
  editingChannel.value = null
  cloningFrom.value = null
  createInitialType.value = type || 'webhook'
  formError.value = ''
  showDrawer.value = true
}

function openEdit(channel) {
  editingChannel.value = channel
  cloningFrom.value = null
  formError.value = ''
  showDrawer.value = true
}

function openClone(channel) {
  editingChannel.value = null
  cloningFrom.value = channel
  createInitialType.value = channel?.type || 'webhook'
  formError.value = ''
  showDrawer.value = true
}

function handleEditChannelFromDetail(channel) {
  closeDeliveryDetail()
  openEdit(channel)
}

async function submitChannelForm(payload) {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  const shouldReturnToRule = Boolean(pendingRule.value)
  let created
  try {
    if (editingChannel.value) {
      await updateAlertChannel(editingChannel.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackUpdated', { name: payload.name }) }
    } else {
      created = await createAlertChannel(payload)
      resetChannelFilters()
      if (!shouldReturnToRule) {
        activeView.value = 'channels'
      }
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackCreated', { name: payload.name }) }
    }
    pendingRule.value = null
    if (!shouldReturnToRule) showDrawer.value = false
    await loadChannels()
    if (shouldReturnToRule) {
      // A slow refresh or a stale list must not drop the channel just created.
      if (created?.id && !channels.value.some(channel => channel.id === created.id)) {
        channels.value = [...channels.value, created]
      }
      showDrawer.value = false
      restoreRuleDraft(created?.id)
    }
  } catch (err) {
    formError.value = redactDeliveryText(err?.message) || t('settings.alerts.feedbackSaveFailed')
  } finally {
    saving.value = false
  }
}

function requestChannelToggle(channel) {
  if (channel.enabled && (!routingKnown.value || routing.value.linked.get(channel.id)?.dependent.length)) {
    disablingChannel.value = channel
    return
  }
  handleToggleEnabled(channel)
}

function disableChannel() {
  const channel = channels.value.find(item => item.id === disablingChannel.value?.id)
  disablingChannel.value = null
  if (channel?.enabled) handleToggleEnabled(channel)
}

async function handleToggleEnabled(channel) {
  if (!channel?.id || togglingChannelIds.value.has(channel.id)) return
  const previousEnabled = Boolean(channel.enabled)
  const nextEnabled = !previousEnabled
  const nextSet = new Set(togglingChannelIds.value)
  nextSet.add(channel.id)
  togglingChannelIds.value = nextSet

  channel.enabled = nextEnabled
  feedbackBanner.value = null
  try {
    const payload = buildSafeTogglePayload(channel, nextEnabled)
    const updated = await updateAlertChannel(channel.id, payload)
    if (updated && typeof updated === 'object') {
      const idx = channels.value.findIndex((item) => item.id === channel.id)
      if (idx >= 0) {
        channels.value[idx] = { ...channels.value[idx], ...updated }
      }
    }
    feedbackBanner.value = {
      ok: true,
      message: nextEnabled
        ? t('settings.alerts.feedbackEnabled', { name: channel.name })
        : t('settings.alerts.feedbackDisabled', { name: channel.name })
    }
  } catch (err) {
    channel.enabled = previousEnabled
    feedbackBanner.value = {
      ok: false,
      message: err?.message || t('settings.alerts.feedbackToggleFailed')
    }
  } finally {
    const cleaned = new Set(togglingChannelIds.value)
    cleaned.delete(channel.id)
    togglingChannelIds.value = cleaned
  }
}

async function handleTest(channel) {
  if (!channel?.id || isAnyBusy.value) return
  testingChannelId.value = channel.id
  feedbackBanner.value = null
  try {
    const delivery = await testAlertChannel(channel.id)
    if (delivery && typeof delivery === 'object') {
      const idx = channels.value.findIndex((item) => item.id === channel.id)
      if (idx >= 0) {
        channels.value[idx] = {
          ...channels.value[idx],
          last_delivery: {
            id: delivery.id,
            status: delivery.status,
            event_type: delivery.event_type,
            target_id: delivery.target_id,
            agent_name: delivery.agent_name,
            title: delivery.title,
            error_message: delivery.error_message || '',
            occurred_at: delivery.occurred_at,
            retry_of_delivery_id: delivery.retry_of_delivery_id,
            created_at: delivery.created_at
          }
        }
      }
    }
    if (delivery?.status === 'sent') {
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackTestSent', { name: channel.name }) }
    } else {
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.feedbackTestFailed', {
          name: channel.name,
          error: deliveryMessage(delivery, delivery?.error_message) || t('settings.alerts.feedbackTestCheckConfig')
        })
      }
    }
    await loadDeliveries(deliveryPage.value, true)
  } catch (err) {
    feedbackBanner.value = { ok: false, message: redactDeliveryText(err?.message) || t('settings.alerts.feedbackTestError') }
  } finally {
    testingChannelId.value = ''
  }
}

function confirmDelete(channel) {
  deletingChannel.value = channel
  deleteError.value = ''
}

function cancelDelete() {
  deletingChannel.value = null
  deleteError.value = ''
}

async function executeDelete() {
  if (!deletingChannel.value || deleting.value) return
  deleting.value = true
  deleteError.value = ''
  try {
    const name = deletingChannel.value.name
    const deletedId = deletingChannel.value.id
    await deleteAlertChannel(deletedId)
    deletingChannel.value = null
    if (ruleChannel.value?.id === deletedId) ruleChannel.value = null
    const filterCleared = deliveryChannelFilter.value === deletedId
    if (filterCleared) {
      deliveryChannelFilter.value = ''
      deliveryPage.value = 1
    }
    feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackDeleted', { name }) }
    if (filterCleared) {
      await Promise.all([loadChannels(), loadDeliveries(1)])
    } else {
      await loadChannels()
    }
  } catch (err) {
    deleteError.value = err?.message || t('settings.alerts.feedbackDeleteFailed')
  } finally {
    deleting.value = false
  }
}

function openMuteDialog() {
  muteError.value = ''
  showMuteDialog.value = true
}

async function submitMute(payload) {
  if (savingMute.value || unmuting.value) return
  savingMute.value = true
  muteError.value = ''
  try {
    const next = await updateAlertMute(payload)
    muteState.value = normalizeAlertMute(next)
    nowTick.value = Date.now()
    showMuteDialog.value = false
    feedbackBanner.value = null
  } catch (err) {
    muteError.value = err?.message || t('settings.alerts.feedbackMuteFailed')
  } finally {
    savingMute.value = false
  }
}

async function handleUnmute() {
  if (unmuting.value || savingMute.value) return
  unmuting.value = true
  try {
    const next = await clearAlertMute()
    muteState.value = normalizeAlertMute(next)
    feedbackBanner.value = {
      ok: true,
      message: t('settings.alerts.feedbackUnmuted')
    }
  } catch (err) {
    feedbackBanner.value = {
      ok: false,
      message: err?.message || t('settings.alerts.feedbackUnmuteFailed')
    }
  } finally {
    unmuting.value = false
  }
}

function handleSearchChange(val) {
  deliverySearch.value = String(val ?? '')
  deliveryPage.value = 1
  cancelPendingSearchDebounce()
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = null
    loadDeliveries(1)
  }, 250)
}

function handleTimeRangeChange(val) {
  if (deliveryTimeRange.value === val) return
  deliveryTimeRange.value = val
  deliveryPage.value = 1
  loadDeliveries(1)
}

function selectStatusFilter(value) {
  if (deliveryStatusFilter.value === value) return
  deliveryStatusFilter.value = value
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handleChannelFilterChange(value) {
  deliveryChannelFilter.value = value
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handleRuleFilterChange(value) {
  deliveryRuleFilter.value = String(value || '').trim()
  if (activeView.value === 'deliveries') {
    emit('update:ruleFilter', deliveryRuleFilter.value)
  }
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handleEventFilterChange(value) {
  deliveryEventFilter.value = value
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handleServiceFilterChange(value) {
  deliveryServiceFilter.value = normalizeServiceId(value)
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handleRemoveFilterChip(key) {
  if (key === 'service' && !requestedView.value && activeView.value === 'deliveries') {
    requestedView.value = 'deliveries'
  }
  if (key === 'q') deliverySearch.value = ''
  else if (key === 'range') deliveryTimeRange.value = ''
  else if (key === 'status') deliveryStatusFilter.value = ''
  else if (key === 'channel') deliveryChannelFilter.value = ''
  else if (key === 'rule') {
    deliveryRuleFilter.value = ''
    if (activeView.value === 'deliveries') emit('update:ruleFilter', '')
  }
  else if (key === 'event') deliveryEventFilter.value = ''
  else if (key === 'service') deliveryServiceFilter.value = ''
  deliveryPage.value = 1
  loadDeliveries(1)
}

function resetDeliveryFilters() {
  cancelPendingSearchDebounce()
  if (!requestedView.value && activeView.value === 'deliveries') {
    requestedView.value = 'deliveries'
  }
  const hadRuleFilter = Boolean(deliveryRuleFilter.value)
  deliverySearch.value = ''
  deliveryTimeRange.value = ''
  deliveryStatusFilter.value = ''
  deliveryChannelFilter.value = ''
  deliveryRuleFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryServiceFilter.value = ''
  if (hadRuleFilter && activeView.value === 'deliveries') {
    emit('update:ruleFilter', '')
  }
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handlePageChange(nextPage) {
  const safePage = Math.max(1, Number(nextPage) || 1)
  if (safePage === deliveryPage.value) return
  loadDeliveries(safePage)
}

async function handleRetryDelivery(item) {
  if (!item?.id || item.status !== 'failed' || isAnyBusy.value || disabledChannelIds.value.has(item.channel_id)) return
  detailRetryError.value = ''
  retryingDeliveryId.value = item.id
  feedbackBanner.value = null
  try {
    const retried = await retryAlertDelivery(item.id)
    const targetName = retried?.channel_name || item.channel_name || item.channel_id
    if (retried?.status === 'sent') {
      feedbackBanner.value = {
        ok: true,
        message: t('settings.alerts.feedbackRetrySent', { name: targetName })
      }
    } else {
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.feedbackRetryFailed', {
          name: targetName,
          error: deliveryMessage(retried, retried?.error_message) || t('settings.alerts.feedbackTestCheckConfig')
        })
      }
    }
    if (retried && typeof retried === 'object') {
      const idx = channels.value.findIndex((ch) => ch.id === retried.channel_id)
      if (idx >= 0) {
        channels.value[idx] = {
          ...channels.value[idx],
          last_delivery: {
            id: retried.id,
            status: retried.status,
            event_type: retried.event_type,
            target_id: retried.target_id,
            agent_name: retried.agent_name,
            title: retried.title,
            error_message: retried.error_message || '',
            occurred_at: retried.occurred_at,
            retry_of_delivery_id: retried.retry_of_delivery_id,
            created_at: retried.created_at
          }
        }
      }
    }
    if (inspectingDelivery.value && inspectingDelivery.value.id === item.id && retried) {
      inspectingDelivery.value = retried
    }
    await loadDeliveries(deliveryPage.value, true)
  } catch (err) {
    const message = deliveryMessage(item, err?.message) || t('settings.alerts.feedbackRetryError')
    if (inspectingDelivery.value?.id === item.id) detailRetryError.value = message
    else feedbackBanner.value = { ok: false, message }
  } finally {
    retryingDeliveryId.value = ''
  }
}

function openClearConfirm() {
  clearDeliveriesError.value = ''
  showClearConfirm.value = true
}

function cancelClearDeliveries() {
  clearDeliveriesError.value = ''
  showClearConfirm.value = false
}

async function executeClearDeliveries() {
  if (!showClearConfirm.value || isAnyBusy.value) return
  cancelPendingSearchDebounce()
  deliveriesRequestSeq++
  clearingDeliveries.value = true
  clearDeliveriesError.value = ''
  try {
    const result = await clearAlertDeliveries()
    showClearConfirm.value = false
    inspectingDelivery.value = null
    deliveries.value = []
    deliveryTotal.value = 0
    deliveryPage.value = 1
    deliveryHasMore.value = false
    setFailureCount(0)
    channels.value = channels.value.map(channel => ({ ...channel, last_delivery: null }))
    feedbackBanner.value = {
      ok: true,
      message: t('settings.alerts.clearHistorySuccess', { deleted: result?.deleted ?? 0 })
    }
    await loadDeliveries(1)
  } catch (err) {
    clearDeliveriesError.value = err?.message || t('settings.alerts.clearHistoryFailed')
  } finally {
    clearingDeliveries.value = false
  }
}

function openDeliveryDetail(item) {
  detailRetryError.value = ''
  inspectingDelivery.value = item
}

function closeDeliveryDetail() {
  inspectingDelivery.value = null
}

async function loadMute() {
  if (loadingMute.value) return
  loadingMute.value = true
  try {
    muteLoadError.value = false
    const res = await fetchAlertMute()
    muteState.value = normalizeAlertMute(res)
    nowTick.value = Date.now()
  } catch {
    muteLoadError.value = true
  } finally {
    loadingMute.value = false
  }
}

function denied(error) {
  return [401, 403].includes(error?.response?.status ?? error?.status) || error?.forbidden
}

let rulesRequestSeq = 0
async function loadRules() {
  const request = ++rulesRequestSeq
  loadingRules.value = true
  rulesError.value = ''
  try {
    const list = await fetchAlertRules()
    if (request === rulesRequestSeq) {
      rules.value = Array.isArray(list) ? list : []
      rulesUpdatedAt.value = new Date().toISOString()
      for (const r of rules.value) {
        if (r?.id && r?.name) knownRuleNames[r.id] = r.name
      }
      if (
        highlightedRuleId.value &&
        activeView.value === 'rules' &&
        highlightedRuleId.value !== consumedDeepLinkRuleId.value
      ) {
        tryOpenDeepLinkedRule(highlightedRuleId.value)
      }
    }
  } catch (err) {
    if (request === rulesRequestSeq) {
      if (denied(err)) {
        rules.value = []
        rulesUpdatedAt.value = ''
        Object.keys(knownRuleNames).forEach(id => delete knownRuleNames[id])
        rulesError.value = t('settings.alerts.incidents.denied')
      } else {
        rulesError.value = redactDeliveryText(err?.message) || t('settings.alerts.rules.loadError')
      }
    }
  } finally {
    if (request === rulesRequestSeq) loadingRules.value = false
  }
}

let channelsRequestSeq = 0
async function loadChannels() {
  const request = ++channelsRequestSeq
  loadingChannels.value = true
  channelsError.value = ''
  try {
    const list = await fetchAlertChannels()
    if (request === channelsRequestSeq) {
      channels.value = Array.isArray(list) ? list : []
      channelsReady.value = true
    }
  } catch (err) {
    if (request !== channelsRequestSeq) return
    if (denied(err)) {
      channels.value = []
      channelsReady.value = false
      channelsError.value = t('settings.alerts.incidents.denied')
    } else {
      channelsError.value = redactDeliveryText(err?.message) || t('settings.alerts.errorLoadChannels')
    }
  } finally {
    if (request === channelsRequestSeq) loadingChannels.value = false
  }
}

let lastDeliveryFilters = ''
const retryPage = ref(1)
async function loadDeliveries(targetPage = deliveryPage.value, refreshSummary = false) {
  cancelPendingSearchDebounce()
  const requestSeq = ++deliveriesRequestSeq
  const filters = JSON.stringify([
    deliverySearch.value.trim(),
    deliveryStatusFilter.value,
    deliveryChannelFilter.value,
    deliveryRuleFilter.value,
    deliveryEventFilter.value,
    deliveryTimeRange.value,
    deliveryServiceFilter.value
  ])
  if (filters !== lastDeliveryFilters) {
    lastDeliveryFilters = filters
    deliveries.value = []
    deliveryTotal.value = 0
    deliveryHasMore.value = false
    deliveryPage.value = 1
    targetPage = 1
  }
  retryPage.value = targetPage
  loadingDeliveries.value = true
  deliveriesError.value = ''
  try {
    const query = {
      status: deliveryStatusFilter.value,
      channel_id: deliveryChannelFilter.value,
      event_type: deliveryEventFilter.value,
      limit: deliveryPageSize.value
    }
    if (deliveryRuleFilter.value) {
      query.rule_id = deliveryRuleFilter.value
    }
    const trimmedSearch = deliverySearch.value.trim()
    if (trimmedSearch) {
      query.q = trimmedSearch
    }
    if (deliveryTimeRange.value) {
      const bounds = computeTimeRangeBounds(deliveryTimeRange.value)
      if (bounds.from) query.from = bounds.from
      if (bounds.to) query.to = bounds.to
    }
    if (deliveryServiceFilter.value) {
      query.service_id = deliveryServiceFilter.value
    }
    if (targetPage > 1) {
      query.page = targetPage
    }
    const updateFailures = failureQuery(query, deliveryTimeRange.value, refreshSummary)
    const raw = await fetchAlertDeliveries(query)
    if (requestSeq !== deliveriesRequestSeq) return
    const pageData = extractDeliveriesPage(raw, targetPage, deliveryPageSize.value)
    const lastPage = Math.max(1, Math.ceil(pageData.total / pageData.page_size))
    if (!pageData.deliveries.length && targetPage > lastPage) {
      return loadDeliveries(lastPage, refreshSummary)
    }
    recordKnownNames(pageData.deliveries)
    deliveries.value = pageData.deliveries
    deliveryPage.value = pageData.page
    deliveryTotal.value = pageData.total
    deliveryHasMore.value = pageData.has_more
    updateFailures?.(pageData)
  } catch (err) {
    if (requestSeq !== deliveriesRequestSeq) return
    if (denied(err)) {
      deliveries.value = []
      deliveryTotal.value = 0
      deliveryHasMore.value = false
      closeDeliveryDetail()
      setFailureCount(null)
      Object.keys(knownServiceNames).forEach(id => delete knownServiceNames[id])
      deliveriesError.value = t('settings.alerts.incidents.denied')
    } else {
      deliveriesError.value = redactDeliveryText(err?.message) || t('settings.alerts.errorLoadDeliveries')
    }
  } finally {
    if (requestSeq === deliveriesRequestSeq) {
      loadingDeliveries.value = false
    }
  }
}

let botsRequestSeq = 0

async function loadManagedBots() {
  if (loadingBots.value) return
  const requestSeq = ++botsRequestSeq
  loadingBots.value = true
  try {
    const res = await fetchTelegramBots()
    if (requestSeq !== botsRequestSeq) return
    managedBots.value = Array.isArray(res?.bots) ? res.bots : []
    botsError.value = false
  } catch {
    if (requestSeq === botsRequestSeq) botsError.value = true
  } finally {
    if (requestSeq === botsRequestSeq) loadingBots.value = false
  }
}

const refreshingAll = ref(false)
async function refreshAll() {
  if (refreshingAll.value || isAnyBusy.value) return
  refreshingAll.value = true
  try {
    await loadAll(true)
  } finally {
    refreshingAll.value = false
  }
}

async function loadAll(refreshSummary = false) {
  await Promise.all([
    loadRules(),
    loadChannels(),
    loadDeliveries(deliveryPage.value, refreshSummary),
    loadMute(),
    loadManagedBots()
  ])
}

onMounted(() => {
  loadAll()
  if (props.initialCreateRule) {
    consumeInitialCreateRule()
  }
  muteTimer = setInterval(() => {
    if (!muteState.value.active) return
    nowTick.value = Date.now()
    if (muteState.value.muted_until) {
      const untilMs = new Date(muteState.value.muted_until).getTime()
      if (!Number.isNaN(untilMs) && untilMs <= nowTick.value) {
        muteState.value = normalizeAlertMute(null)
      }
    }
  }, 30000)
})

onUnmounted(() => {
  if (muteTimer) {
    clearInterval(muteTimer)
    muteTimer = null
  }
  cancelPendingSearchDebounce()
  rulesRequestSeq += 1
  deliveriesRequestSeq += 1
  channelsRequestSeq += 1
  botsRequestSeq += 1
})
</script>

<style scoped>
.settings-alerts {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.settings-alerts :deep(.page-header) { margin-bottom: 0; }
.settings-alerts--standalone :deep(.page-header) { margin-bottom: calc(-1 * var(--space-1)); }
.settings-alerts--standalone :deep(.incidents) { margin-top: calc(-1 * var(--space-2)); }

.alerts-refresh {
  width: var(--control-height-md);
  padding-inline: 0;
  font-size: 1.125rem;
}
@media (max-width: 720px) {
  .alerts-mute { width: var(--control-height-md); padding-inline: 0; font-size: 1.125rem; }
  .alerts-mute-label { display: none; }
}
.alerts-feedback {
  position: sticky;
  top: 3.25rem;
  z-index: 2;
  overflow-wrap: break-word; word-break: normal;
}
.alerts-feedback.base-callout--success { padding-block: var(--space-2); background: var(--color-bg-surface); }

.alerts-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.alerts-channels {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
}

.alerts-no-matches {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.alerts-channels :is(h2, h3) {
  font-size: var(--text-base);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  margin: 0;
}

.alerts-channels__list {
  container: channels / inline-size;
  margin: 0;
  padding: 0;
  min-width: 0;
  list-style: none;
  background: var(--color-bg-surface);
  border-block: 1px solid var(--color-border-default);
  box-shadow: none;
}

.alerts-onboarding {
  container: channels / inline-size;
  margin: 0;
  padding: var(--space-5);
  min-width: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: none;
}

.channel-tools :deep(.filter-toolbar__search) { max-width: 26rem; }
.channel-tools :deep(.filter-toolbar__segments) { margin-inline-start: auto; }

@media (max-width: 640px) {
  .channel-tools :deep(.filter-toolbar__search) { max-width: none; }
  .channel-tools :deep(.base-segmented__item) { padding-inline: var(--space-1-5); }
}
@media (max-width: 410px) {
  .channel-tools :deep(.base-segmented__count) { display: none; }
  .channel-tools :deep(.base-segmented__item) { padding-inline: var(--space-1); }
}

.alerts-mute-banner, .alerts-mute-banner__meta, .alerts-mute-banner__actions {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.alerts-mute-banner {
  padding: var(--space-2-5) var(--space-4);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-card);
  font-size: var(--text-sm);
  color: var(--color-warning-text);
}
.alerts-mute-banner__remaining {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  padding: 1px var(--space-2);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-full);
}
.alerts-mute-banner__reason { min-width: 0; max-width: 100%; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.alerts-mute-banner__actions { margin-inline-start: auto; }
.alerts-onboarding p { margin: var(--space-1-5) 0 var(--space-4); color: var(--color-text-muted); font-size: var(--text-sm); }

.alerts-starters {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}
.alerts-starter-card {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  text-align: start;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.5;
  background: var(--color-bg-subtle);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.alerts-starter-card strong { color: var(--color-text-primary); font-weight: var(--font-medium); }
.alerts-starter-card__icon { display: inline-flex; font-size: 1.125rem; color: var(--color-text-secondary); }
.alerts-starter-card__desc { grid-column: 2 / 4; font-size: var(--text-xs); color: var(--color-text-muted); }
.alerts-starter-card:hover { background: var(--color-bg-hover); border-color: var(--color-border-strong); color: var(--color-text-primary); }
.alerts-starter-card:focus-visible { outline: none; box-shadow: var(--shadow-focus); }

@container channels (max-width: 35rem) {
  .alerts-starters { grid-template-columns: minmax(0, 1fr); }
  .alerts-starter-card { gap: var(--space-1) var(--space-2); }
}

@media (max-width: 640px) {
  .settings-alerts { gap: var(--space-3); }
  .alerts-content { gap: var(--space-4); }
}

@media (max-width: 539px) {
  :lang(en) .alerts-create { width: var(--control-height-md); padding-inline: 0; }
  :lang(en) .alerts-create .alerts-action-label { display: none; }
}

@media (max-width: 359px) {
  .alerts-create { width: var(--control-height-md); padding-inline: 0; }
  .alerts-create .alerts-action-label { display: none; }
}
</style>
