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
          v-if="!muteState.active"
          variant="ghost"
          class="alerts-mute"
          :disabled="loadingMute || Boolean(muteLoadError)"
          :aria-label="t('settings.alerts.muteBtn')"
          :title="t('settings.alerts.muteBtn')"
          data-testid="alert-mute-btn"
          @click="openMuteDialog"
        >
          <span class="i-ph-bell-slash" aria-hidden="true"></span>
          <span class="alerts-action-label">{{ t('settings.alerts.muteBtn') }}</span>
        </BaseButton>
        <BaseButton
          variant="primary"
          class="alerts-create"
          :aria-label="t('settings.alerts.addChannelBtn')"
          :title="t('settings.alerts.addChannelBtn')"
          data-testid="alert-create-btn"
          @click="openCreate()"
        >
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span class="alerts-action-label">{{ t('settings.alerts.addChannelBtn') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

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

      <section
        v-if="activeView === 'channels' && (!channelsError || channels.length)"
        class="alerts-channels"
        data-testid="alert-channels-section"
        :aria-label="t('settings.alerts.channelsTitle')"
      >
        <input
          v-if="channels.length > 6 || channelSearch"
          v-model="channelSearch"
          type="search"
          class="channel-search"
          :placeholder="t('settings.alerts.searchChannel')"
          :aria-label="t('settings.alerts.searchChannel')"
          data-testid="alert-channel-search"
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
          <BaseButton size="sm" variant="ghost" @click="channelSearch = ''">{{ t('settings.alerts.resetSearch') }}</BaseButton>
        </div>
        <ul v-else class="alerts-channels__list" role="list" :aria-busy="loadingChannels">
          <AlertChannelCard
            v-for="channel in visibleChannels"
            :key="channel.id"
            :channel="channel"
            :failed-delivery="lastFailure(channel)"
            :managed-bots="managedBots"
            :toggling="togglingChannelIds.has(channel.id)"
            :testing="testingChannelId === channel.id"
            :busy="Boolean(testingChannelId || retryingDeliveryId || clearingDeliveries)"
            @toggle="handleToggleEnabled"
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
        :sending="Boolean(testingChannelId)"
        :deliveries="filteredDeliveries"
        :loading="loadingDeliveries"
        :clearing="clearingDeliveries"
        :error="deliveriesError"
        :retrying-delivery-id="retryingDeliveryId"
        :search-query="deliverySearch"
        :time-range="deliveryTimeRange"
        :status-filter="deliveryStatusFilter"
        :channel-filter="deliveryChannelFilter"
        :event-filter="deliveryEventFilter"
        :service-filter="deliveryServiceFilter"
        :channel-filter-options="channelFilterOptions"
        :event-filter-options="eventFilterOptions"
        :service-filter-options="serviceFilterOptions"
        :has-active-filter="hasActiveDeliveryFilter"
        :page="deliveryPage"
        :page-size="deliveryPageSize"
        :total="deliveryTotal"
        :has-more="deliveryHasMore"
        @refresh="loadDeliveries(deliveriesError ? retryPage : deliveryPage)"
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
        @update:event-filter="handleEventFilterChange"
        @update:service-filter="handleServiceFilterChange"
      />
    </div>

    <!-- Channel Create / Edit / Clone Drawer -->
    <AlertChannelDrawer
      v-model="showDrawer"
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
      :channels="channels"
      :retrying="Boolean(inspectingDelivery && retryingDeliveryId === inspectingDelivery.id)"
      @close="closeDeliveryDetail"
      @retry="handleRetryDelivery"
      @edit-channel="handleEditChannelFromDetail"
      :busy="Boolean(testingChannelId || retryingDeliveryId || clearingDeliveries)"
      :retry-error="detailRetryError"
    />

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
  ALERT_EVENT_TYPES,
  clearAlertDeliveries,
  clearAlertMute,
  createAlertChannel,
  deleteAlertChannel,
  extractDeliveriesPage,
  fetchAlertChannels,
  fetchAlertDeliveries,
  fetchAlertMute,
  normalizeAlertMute,
  retryAlertDelivery,
  testAlertChannel,
  updateAlertChannel,
  updateAlertMute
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
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import AlertChannelCard from '../alerts/AlertChannelCard.vue'
import AlertChannelDrawer from '../alerts/AlertChannelDrawer.vue'
import AlertChannelIcon from '../alerts/AlertChannelIcon.vue'
import AlertDeliveryDetailDrawer from '../alerts/AlertDeliveryDetailDrawer.vue'
import AlertDeliveryPanel from '../alerts/AlertDeliveryPanel.vue'
import AlertMuteDialog from '../alerts/AlertMuteDialog.vue'
import {
  buildSafeTogglePayload,
  channelTypeLabel,
  channelTargetSummary,
  computeTimeRangeBounds,
  deliveryMessage,
  eventLabel,
  formatDeliveryTime,
  formatRemainingDuration,
  normalizeServiceId,
  normalizeViewMode
} from '../alerts/alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  embedded: { type: Boolean, default: true },
  initialServiceId: { type: [String, Number], default: '' },
  initialView: { type: String, default: '' }
})

const emit = defineEmits(['update:serviceFilter', 'update:view'])

const { locale, t } = useI18n()
const eventTypes = ALERT_EVENT_TYPES

const requestedView = ref(normalizeViewMode(props.initialView))
const channelsReady = ref(false)
const channels = ref([])
const channelSearch = ref('')
const visibleChannels = computed(() => {
  const term = channelSearch.value.trim().toLowerCase()
  if (!term) return channels.value
  return channels.value.filter(channel => [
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

const deliveries = ref([])
const loadingDeliveries = ref(false)
const deliveriesError = ref('')
const deliverySearch = ref('')
const deliveryTimeRange = ref('')
const deliveryStatusFilter = ref('')
const deliveryChannelFilter = ref('')
const deliveryEventFilter = ref('')
const deliveryServiceFilter = ref(normalizeServiceId(props.initialServiceId))
const deliveryPage = ref(1)
const deliveryPageSize = ref(50)
const deliveryTotal = ref(0)
const deliveryHasMore = ref(false)
const knownServiceNames = reactive({})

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

watch(
  () => props.initialServiceId,
  (next) => {
    const normalized = normalizeServiceId(next)
    if (deliveryServiceFilter.value !== normalized) {
      deliveryServiceFilter.value = normalized
      deliveryPage.value = 1
      loadDeliveries(1)
    }
  }
)

watch(() => props.initialView, next => { requestedView.value = normalizeViewMode(next) })

watch(deliveryServiceFilter, (next) => {
  emit('update:serviceFilter', normalizeServiceId(next))
})

const activeView = computed({
  get() {
    if (requestedView.value) return requestedView.value
    if (deliveryServiceFilter.value) return 'deliveries'
    return props.embedded || (channelsReady.value && !channels.value.length) ? 'channels' : 'deliveries'
  },
  set(view) {
    requestedView.value = view
    emit('update:view', view)
  }
})

const viewOptions = computed(() => {
  const channels = { id: 'channels', label: t('settings.alerts.viewChannels') }
  const deliveries = { id: 'deliveries', label: t('settings.alerts.viewDeliveries') }
  return props.embedded ? [channels, deliveries] : [deliveries, channels]
})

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
    deliveryEventFilter.value ||
    deliveryServiceFilter.value
  )
)

function recordKnownServiceNames(list) {
  for (const item of list || []) {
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

const channelFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.allChannels') },
  ...channels.value.map((ch) => ({
    value: ch.id,
    label: `${ch.name} (${channelTypeLabel(ch.type, t)})`
  }))
])

const eventFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.allEventsFilter') },
  ...eventTypes.map((ev) => ({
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
  // The newest failed delivery may be outside the current page or filters.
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
  deliverySearch.value = ''
  deliveryTimeRange.value = ''
  deliveryStatusFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryPage.value = 1
  activeView.value = 'deliveries'
  loadDeliveries(1)
}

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
  try {
    if (editingChannel.value) {
      await updateAlertChannel(editingChannel.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackUpdated', { name: payload.name }) }
    } else {
      await createAlertChannel(payload)
      channelSearch.value = ''
      activeView.value = 'channels'
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackCreated', { name: payload.name }) }
    }
    showDrawer.value = false
    await loadChannels()
  } catch (err) {
    formError.value = err?.message || t('settings.alerts.feedbackSaveFailed')
  } finally {
    saving.value = false
  }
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
  if (!channel?.id || testingChannelId.value || retryingDeliveryId.value || clearingDeliveries.value) return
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
          error: delivery?.error_message || t('settings.alerts.feedbackTestCheckConfig')
        })
      }
    }
    await loadDeliveries(deliveryPage.value)
  } catch (err) {
    feedbackBanner.value = { ok: false, message: err?.message || t('settings.alerts.feedbackTestError') }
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
  if (key === 'q') deliverySearch.value = ''
  else if (key === 'range') deliveryTimeRange.value = ''
  else if (key === 'status') deliveryStatusFilter.value = ''
  else if (key === 'channel') deliveryChannelFilter.value = ''
  else if (key === 'event') deliveryEventFilter.value = ''
  else if (key === 'service') deliveryServiceFilter.value = ''
  deliveryPage.value = 1
  loadDeliveries(1)
}

function resetDeliveryFilters() {
  cancelPendingSearchDebounce()
  deliverySearch.value = ''
  deliveryTimeRange.value = ''
  deliveryStatusFilter.value = ''
  deliveryChannelFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryServiceFilter.value = ''
  deliveryPage.value = 1
  loadDeliveries(1)
}

function handlePageChange(nextPage) {
  const safePage = Math.max(1, Number(nextPage) || 1)
  if (safePage === deliveryPage.value) return
  loadDeliveries(safePage)
}

async function handleRetryDelivery(item) {
  if (!item?.id || item.status !== 'failed' || retryingDeliveryId.value || testingChannelId.value || clearingDeliveries.value) return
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
            created_at: retried.created_at
          }
        }
      }
    }
    if (inspectingDelivery.value && inspectingDelivery.value.id === item.id && retried) {
      inspectingDelivery.value = retried
    }
    await loadDeliveries(deliveryPage.value)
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
  if (!showClearConfirm.value || clearingDeliveries.value || testingChannelId.value || retryingDeliveryId.value) return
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
    if (request === channelsRequestSeq) channelsError.value = err?.message || t('settings.alerts.errorLoadChannels')
  } finally {
    if (request === channelsRequestSeq) loadingChannels.value = false
  }
}

let lastDeliveryFilters = ''
const retryPage = ref(1)
async function loadDeliveries(targetPage = deliveryPage.value) {
  cancelPendingSearchDebounce()
  const requestSeq = ++deliveriesRequestSeq
  const filters = JSON.stringify([deliverySearch.value.trim(), deliveryStatusFilter.value,
    deliveryChannelFilter.value, deliveryEventFilter.value, deliveryTimeRange.value, deliveryServiceFilter.value])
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
    const raw = await fetchAlertDeliveries(query)
    if (requestSeq !== deliveriesRequestSeq) return
    const pageData = extractDeliveriesPage(raw, targetPage, deliveryPageSize.value)
    const lastPage = Math.max(1, Math.ceil(pageData.total / pageData.page_size))
    if (!pageData.deliveries.length && targetPage > lastPage) {
      return loadDeliveries(lastPage)
    }
    recordKnownServiceNames(pageData.deliveries)
    deliveries.value = pageData.deliveries
    deliveryPage.value = pageData.page
    deliveryTotal.value = pageData.total
    deliveryHasMore.value = pageData.has_more
  } catch (err) {
    if (requestSeq !== deliveriesRequestSeq) return
    deliveriesError.value = err?.message || t('settings.alerts.errorLoadDeliveries')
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

async function loadAll() {
  await Promise.all([loadChannels(), loadDeliveries(deliveryPage.value), loadMute(), loadManagedBots()])
}

onMounted(() => {
  loadAll()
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

.alerts-feedback {
  position: sticky;
  top: 3.25rem;
  z-index: 2;
  overflow-wrap: anywhere;
}

.alerts-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-6);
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
  padding: var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.alerts-channels :is(h2, h3) {
  font-size: var(--text-base);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  margin: 0;
}

.alerts-channels__list,
.alerts-onboarding {
  container: channels / inline-size;
  margin: 0;
  padding: 0;
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  min-width: 0;
  list-style: none;
}

.channel-search {
  min-height: var(--control-height-md);
  max-width: 18rem;
  min-width: 0;
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  font: inherit;
}

.alerts-mute-banner, .alerts-mute-banner__meta, .alerts-mute-banner__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.alerts-mute-banner {
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-warning-text);
}
.alerts-mute-banner__reason { color: var(--color-text-secondary); overflow-wrap: anywhere; }
.alerts-mute-banner__actions { margin-inline-start: auto; }
.alerts-onboarding { padding: var(--space-6); }
.alerts-onboarding p { margin: var(--space-1-5) 0 var(--space-5); color: var(--color-text-muted); font-size: var(--text-sm); }

.alerts-starters {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-1) var(--space-4);
}
.alerts-starter-card {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  padding: var(--space-3-5) var(--space-4);
  border: 0;
  border-radius: var(--radius-lg);
  text-align: start;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.5;
  background: transparent;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.alerts-starter-card strong { color: var(--color-text-primary); font-weight: var(--font-medium); }
.alerts-starter-card__icon { display: inline-flex; font-size: 1.125rem; color: var(--color-text-secondary); }
.alerts-starter-card__desc { grid-column: 2 / 4; font-size: var(--text-xs); color: var(--color-text-muted); }
.alerts-starter-card:hover { background: var(--color-bg-subtle); color: var(--color-primary); }
.alerts-starter-card:focus-visible, .channel-search:focus-visible { outline: none; box-shadow: var(--shadow-focus); }

@container channels (max-width: 35rem) {
  .alerts-starters { grid-template-columns: minmax(0, 1fr); }
  .alerts-starter-card { gap: var(--space-1) var(--space-2); }
}

@media (max-width: 640px) {
  .alerts-mute { width: var(--control-height-md); padding-inline: 0; }
  .alerts-mute .alerts-action-label { display: none; }
  .alerts-onboarding { padding: var(--space-4); }
  .alerts-content { gap: var(--space-5); }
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
