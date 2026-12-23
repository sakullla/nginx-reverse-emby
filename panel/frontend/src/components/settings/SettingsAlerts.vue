<template>
  <div class="settings-alerts" :class="{ 'settings-alerts--standalone': !embedded }">
    <PageHeader
      v-if="!embedded"
      class="alerts-page-header"
      :title="t('settings.alerts.pageTitle')"
      :description="t('settings.alerts.pageDesc')"
    >
      <template #actions>
        <div class="alerts-header-actions">
          <BaseButton
            :variant="muteState.active ? 'secondary' : 'ghost'"
            data-testid="alert-mute-btn"
            @click="openMuteDialog"
          >
            <span :class="muteState.active ? 'i-ph-bell-slash-fill' : 'i-ph-bell-slash'" aria-hidden="true"></span>
            <span>{{ muteState.active ? t('settings.alerts.muteActiveBtn') : t('settings.alerts.muteBtn') }}</span>
          </BaseButton>
          <BaseButton variant="primary" data-testid="alert-create-btn" @click="openCreate()">
            <span class="i-ph-plus-bold" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.addChannelBtn') }}</span>
          </BaseButton>
        </div>
      </template>
    </PageHeader>

    <header v-else class="alerts-hero alerts-hero--compact">
      <div class="alerts-hero__text">
        <h2 class="alerts-hero__title">{{ t('settings.alerts.title') }}</h2>
        <p class="alerts-hero__desc">{{ t('settings.alerts.pageDesc') }}</p>
      </div>
      <div class="alerts-header-actions">
        <BaseButton
          :variant="muteState.active ? 'secondary' : 'ghost'"
          data-testid="alert-mute-btn"
          @click="openMuteDialog"
        >
          <span :class="muteState.active ? 'i-ph-bell-slash-fill' : 'i-ph-bell-slash'" aria-hidden="true"></span>
          <span>{{ muteState.active ? t('settings.alerts.muteActiveBtn') : t('settings.alerts.muteBtn') }}</span>
        </BaseButton>
        <BaseButton variant="primary" data-testid="alert-create-btn" @click="openCreate()">
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span>{{ t('settings.alerts.addChannelBtn') }}</span>
        </BaseButton>
      </div>
    </header>

    <BeginnerTip
      :title="t('settings.alerts.beginnerTip.title')"
      :description="t('settings.alerts.beginnerTip.desc')"
      :badge="true"
      icon="i-ph-bell-ringing"
      tone="accent"
      compact
      dismissible
      storage-key="nre:tip:alerts"
    />

    <!-- Active Global Mute Banner -->
    <BaseCallout
      v-if="muteState.active"
      tone="warning"
      :title="t('settings.alerts.muteBannerTitle')"
      live
      data-testid="alert-mute-banner"
    >
      <p class="alerts-mute-banner__meta">
        <span>{{ t('settings.alerts.muteRemaining', { duration: muteRemainingText }) }}</span>
        <span aria-hidden="true">·</span>
        <span>{{ t('settings.alerts.muteBannerUntil', { until: formatDateTime(muteState.muted_until, locale) }) }}</span>
      </p>
      <p v-if="muteState.reason" class="alerts-mute-banner__reason">
        {{ t('settings.alerts.muteBannerReason', { reason: muteState.reason }) }}
      </p>
      <template #actions>
        <BaseButton variant="secondary" size="sm" @click="openMuteDialog">
          {{ t('settings.alerts.muteAdjustBtn') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          :loading="unmuting"
          data-testid="alert-unmute-btn"
          @click="handleUnmute"
        >
          {{ unmuting ? t('settings.alerts.unmutingBtn') : t('settings.alerts.unmuteBtn') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <!-- Overview Bar: Condensed Stats + Focus View Switcher -->
    <div class="alerts-overview-bar">
      <dl
        v-if="!loadingChannels && !channelsError"
        class="alerts-stats"
        :aria-label="t('settings.alerts.statsAria')"
        data-testid="alerts-stats-grid"
      >
        <div class="alerts-stat">
          <dt class="alerts-stat__label">{{ t('settings.alerts.statChannels') }}</dt>
          <dd class="alerts-stat__value">{{ channels.length }}</dd>
        </div>
        <div class="alerts-stat">
          <dt class="alerts-stat__label">{{ t('settings.alerts.statEnabled') }}</dt>
          <dd class="alerts-stat__value" :class="{ 'alerts-stat__value--success': enabledCount > 0 }">{{ enabledCount }}</dd>
        </div>
        <div class="alerts-stat">
          <dt class="alerts-stat__label">{{ t('settings.alerts.statSent') }}</dt>
          <dd class="alerts-stat__value alerts-stat__value--success">{{ recentSentCount }}</dd>
        </div>
        <div class="alerts-stat">
          <dt class="alerts-stat__label">{{ t('settings.alerts.statFailed') }}</dt>
          <dd class="alerts-stat__value" :class="{ 'alerts-stat__value--danger': recentFailedCount > 0 }">{{ recentFailedCount }}</dd>
        </div>
        <div v-if="muteState.active" class="alerts-stat">
          <dt class="alerts-stat__label">{{ t('settings.alerts.statMute') }}</dt>
          <dd class="alerts-stat__value alerts-stat__value--warning">{{ t('settings.alerts.statMuteActive') }}</dd>
        </div>
      </dl>

      <BaseSegmented
        v-model="activeView"
        :options="viewOptions"
        :aria-label="t('settings.alerts.viewSwitcherAria')"
        size="sm"
        data-testid="alerts-view-switcher"
      />
    </div>

    <!-- Action Feedback Banner -->
    <BaseCallout
      v-if="feedbackBanner"
      :tone="feedbackBanner.ok ? 'success' : 'danger'"
      compact
      live
      dismissible
      data-testid="alert-feedback"
      @dismiss="feedbackBanner = null"
    >
      {{ feedbackBanner.message }}
    </BaseCallout>

    <!-- Notification Channels Section -->
    <SectionCard
      v-if="showChannelsSection"
      class="alerts-panel"
      :title="t('settings.alerts.channelsTitle')"
      :heading-tag="embedded ? 'h3' : 'h2'"
      data-testid="alert-channels-section"
    >
      <template #description>
        <span class="alerts-section-desc">
          {{ t('settings.alerts.channelsHint') }}
          <InfoTip :label="t('settings.alerts.channelsTitle')" :content="t('settings.alerts.channelsDesc')" placement="bottom" />
        </span>
      </template>

      <SkeletonList
        v-if="loadingChannels"
        variant="rows"
        :count="2"
        :label="t('settings.alerts.loadingChannels')"
        data-testid="alerts-loading"
      />

      <ErrorState
        v-else-if="channelsError"
        compact
        :title="t('settings.alerts.loadErrorTitle')"
        :message="channelsError"
        :retrying="loadingChannels"
        data-testid="alerts-error"
        @retry="loadAll"
      />

      <div v-else-if="!channels.length" class="alerts-empty-onboarding" data-testid="alerts-empty">
        <EmptyState
          class="alerts-empty-onboarding__head"
          illustration="generic"
          compact
          :title="t('settings.alerts.emptyTitle')"
          :description="t('settings.alerts.emptyDesc')"
        />

        <div class="alerts-capabilities" aria-hidden="false">
          <span class="alerts-capability-pill">
            <span class="i-ph-heartbeat" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.emptyCapabilities.serviceHealth') }}</span>
          </span>
          <span class="alerts-capability-pill">
            <span class="i-ph-hard-drives" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.emptyCapabilities.nodeOffline') }}</span>
          </span>
          <span class="alerts-capability-pill">
            <span class="i-ph-certificate" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.emptyCapabilities.sslExpiry') }}</span>
          </span>
          <span class="alerts-capability-pill">
            <span class="i-ph-chart-line-up" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.emptyCapabilities.trafficQuota') }}</span>
          </span>
        </div>

        <div class="alerts-starters">
          <p class="alerts-starters__title">{{ t('settings.alerts.emptyStartersTitle') }}</p>
          <div class="alerts-starters__grid">
            <button
              v-for="starter in emptyStarters"
              :key="starter.type"
              type="button"
              class="alerts-starter-card"
              data-testid="alert-empty-starter"
              :data-channel-type="starter.type"
              @click="openCreate(starter.type)"
            >
              <span class="alerts-starter-card__icon" aria-hidden="true">
                <AlertChannelIcon :type="starter.type" />
              </span>
              <span class="alerts-starter-card__body">
                <strong class="alerts-starter-card__title">{{ starter.title }}</strong>
                <span class="alerts-starter-card__desc">{{ starter.desc }}</span>
              </span>
              <span class="alerts-starter-card__cta">{{ t('settings.alerts.emptyStarterCta') }} →</span>
            </button>
          </div>
        </div>
      </div>

      <ul v-else class="alerts-channel-grid" role="list">
        <AlertChannelCard
          v-for="channel in channels"
          :key="channel.id"
          :channel="channel"
          :managed-bots="managedBots"
          :toggling="togglingChannelIds.has(channel.id)"
          :testing="testingChannelId === channel.id"
          @toggle="handleToggleEnabled"
          @test="handleTest"
          @edit="openEdit"
          @clone="openClone"
          @delete="confirmDelete"
        />
      </ul>
    </SectionCard>

    <ErrorState
      v-if="channelsError && !showChannelsSection"
      compact
      :title="t('settings.alerts.loadErrorTitle')"
      :message="channelsError"
      :retrying="loadingChannels"
      data-testid="alerts-error"
      @retry="loadAll"
    />

    <!-- Delivery History Section -->
    <AlertDeliveryPanel
      v-if="showDeliveriesSection"
      :embedded="embedded"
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
      @refresh="loadDeliveries(deliveryPage)"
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

    <!-- Channel Create / Edit / Clone Drawer -->
    <AlertChannelDrawer
      v-model="showDrawer"
      :editing-channel="editingChannel"
      :cloning-from="cloningFrom"
      :initial-type="createInitialType"
      :managed-bots="managedBots"
      :saving="saving"
      :server-error="formError"
      @submit="submitChannelForm"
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
      @copy-error="(msg) => { feedbackBanner = { ok: false, message: msg } }"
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
  BaseSegmented,
  BeginnerTip,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  InfoTip,
  PageHeader,
  SectionCard,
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
  computeTimeRangeBounds,
  eventLabel,
  formatDateTime,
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

const activeView = ref(
  normalizeViewMode(props.initialView, Boolean(normalizeServiceId(props.initialServiceId)))
)

const channels = ref([])
const managedBots = ref([])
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

const overviewSentCount = ref(0)
const overviewFailedCount = ref(0)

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
const testingChannelId = ref('')
const retryingDeliveryId = ref('')

const showDrawer = ref(false)
const editingChannel = ref(null)
const cloningFrom = ref(null)
const createInitialType = ref('webhook')
const saving = ref(false)
const formError = ref('')

const inspectingDelivery = ref(null)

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
      if (normalized && !props.initialView) {
        activeView.value = 'deliveries'
      }
      deliveryPage.value = 1
      loadDeliveries(1)
    }
  }
)

watch(
  () => props.initialView,
  (next) => {
    const normalized = normalizeViewMode(next, Boolean(deliveryServiceFilter.value))
    if (activeView.value !== normalized) {
      activeView.value = normalized
    }
  }
)

watch(deliveryServiceFilter, (next) => {
  emit('update:serviceFilter', normalizeServiceId(next))
})

watch(activeView, (next) => {
  emit('update:view', next)
})

const showChannelsSection = computed(() => activeView.value === 'all' || activeView.value === 'channels')
const showDeliveriesSection = computed(() => activeView.value === 'all' || activeView.value === 'deliveries')

const enabledCount = computed(() => channels.value.filter((ch) => ch.enabled).length)
const recentSentCount = computed(() => overviewSentCount.value)
const recentFailedCount = computed(() => overviewFailedCount.value)

const viewOptions = computed(() => [
  { value: 'all', label: t('settings.alerts.viewAll') },
  { value: 'channels', label: t('settings.alerts.viewChannels'), count: channels.value.length },
  { value: 'deliveries', label: t('settings.alerts.viewDeliveries'), count: Math.max(deliveryTotal.value, deliveries.value.length) }
])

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
  if (!deletingChannel.value) return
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
  savingMute.value = true
  muteError.value = ''
  try {
    const next = await updateAlertMute(payload)
    muteState.value = normalizeAlertMute(next)
    nowTick.value = Date.now()
    showMuteDialog.value = false
    feedbackBanner.value = {
      ok: true,
      message: t('settings.alerts.feedbackMuted', {
        until: formatDateTime(muteState.value.muted_until, locale.value)
      })
    }
  } catch (err) {
    muteError.value = err?.message || t('settings.alerts.feedbackMuteFailed')
  } finally {
    savingMute.value = false
  }
}

async function handleUnmute() {
  if (unmuting.value) return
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
  deliveryPage.value = safePage
  loadDeliveries(safePage)
}

async function handleRetryDelivery(item) {
  if (!item?.id || retryingDeliveryId.value) return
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
          error: retried?.error_message || t('settings.alerts.feedbackTestCheckConfig')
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
    feedbackBanner.value = {
      ok: false,
      message: err?.message || t('settings.alerts.feedbackRetryError')
    }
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
    overviewSentCount.value = 0
    overviewFailedCount.value = 0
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
  inspectingDelivery.value = item
}

function closeDeliveryDetail() {
  inspectingDelivery.value = null
}

async function loadMute() {
  try {
    const res = await fetchAlertMute()
    muteState.value = normalizeAlertMute(res)
    nowTick.value = Date.now()
  } catch {
    muteState.value = normalizeAlertMute(null)
  }
}

async function loadChannels() {
  loadingChannels.value = true
  channelsError.value = ''
  try {
    channels.value = await fetchAlertChannels()
  } catch (err) {
    channelsError.value = err?.message || t('settings.alerts.errorLoadChannels')
  } finally {
    loadingChannels.value = false
  }
}

async function loadDeliveries(targetPage = deliveryPage.value) {
  cancelPendingSearchDebounce()
  const requestSeq = ++deliveriesRequestSeq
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
    recordKnownServiceNames(pageData.deliveries)
    deliveries.value = pageData.deliveries
    deliveryPage.value = pageData.page
    deliveryTotal.value = pageData.total
    deliveryHasMore.value = pageData.has_more

    if (
      !deliveryStatusFilter.value &&
      !deliveryChannelFilter.value &&
      !deliveryEventFilter.value &&
      !deliverySearch.value.trim() &&
      !deliveryTimeRange.value &&
      pageData.page === 1
    ) {
      overviewSentCount.value = pageData.deliveries.filter((item) => item.status === 'sent').length
      overviewFailedCount.value = pageData.deliveries.filter((item) => item.status === 'failed').length
    }
  } catch (err) {
    if (requestSeq !== deliveriesRequestSeq) return
    deliveriesError.value = err?.message || t('settings.alerts.errorLoadDeliveries')
  } finally {
    if (requestSeq === deliveriesRequestSeq) {
      loadingDeliveries.value = false
    }
  }
}

async function loadManagedBots() {
  try {
    const res = await fetchTelegramBots()
    managedBots.value = Array.isArray(res?.bots) ? res.bots : []
  } catch {
    managedBots.value = []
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
})
</script>

<style scoped>
.settings-alerts {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.settings-alerts :deep(.page-header) {
  margin-bottom: 0;
}

.alerts-header-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.alerts-hero {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
}

.alerts-hero__text {
  min-width: 0;
  flex: 1 1 16rem;
}

.alerts-hero__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.02em;
  line-height: 1.25;
}

.alerts-hero__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.alerts-mute-banner__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.alerts-mute-banner__reason {
  margin-top: var(--space-1);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.alerts-overview-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.alerts-stats {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1-5) var(--space-5);
  margin: 0;
  padding: 0 var(--space-1);
}

.alerts-stat {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1-5);
}

.alerts-stat__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alerts-stat__value {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.alerts-stat__value--success {
  color: var(--color-success-text);
}

.alerts-stat__value--danger {
  color: var(--color-danger-text);
}

.alerts-stat__value--warning {
  color: var(--color-warning-text);
}

.alerts-section-desc {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}

.alerts-channel-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(19rem, 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: 0;
  list-style: none;
}

.alerts-empty-onboarding {
  display: grid;
  gap: var(--space-4);
}

.alerts-capabilities {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--space-2);
}

.alerts-capability-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) var(--space-3);
  border-radius: var(--radius-pill);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.alerts-capability-pill [class^="i-ph-"] {
  color: var(--color-primary);
  font-size: 0.875rem;
}

.alerts-starters {
  display: grid;
  gap: var(--space-2-5);
}

.alerts-starters__title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  text-align: center;
}

.alerts-starters__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
  gap: var(--space-3);
}

.alerts-starter-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.alerts-starter-card:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.alerts-starter-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alerts-starter-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-lg);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 1.125rem;
}

.alerts-starter-card__body {
  display: grid;
  gap: 2px;
}

.alerts-starter-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.alerts-starter-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.alerts-starter-card__cta {
  margin-top: auto;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
}

@media (max-width: 640px) {
  .alerts-channel-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
