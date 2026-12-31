<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-audit"
  >
    <FilterToolbar
      ref="toolbar"
      compact
      class="logs-filter-toolbar"
      :before-done="() => timeFilter?.apply()"
      :search="auditFilter.q"
      :search-placeholder="t('logs.auditKeywordPlaceholder')"
      :search-label="t('logs.auditKeywordLabel')"
      :chips="auditChips"
      :filter-title="t('logs.filtersTitle')"
      @update:search="handleAuditSearch"
      @remove-chip="removeAuditChip"
      @clear-all="resetAuditFilters"
    >
      <template #filters="{ close }">
        <div class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.resourceKindLabel') }}</span>
          <BaseSelect
            :model-value="auditFilter.targetKind"
            :options="auditKindOptions"
            :aria-label="t('logs.resourceKindLabel')"
            :placeholder="t('logs.allResources')"
            :teleport="false"
            data-testid="audit-filter-kind"
            @update:model-value="handleAuditKindChange"
          />
        </div>

        <LogFilterChoices
          :label="t('logs.resultLabel')"
          :model-value="auditFilter.result"
          :options="auditResultPills"
          prefix="audit-result-pill"
          group-id="audit-filter-result"
          @update:model-value="selectAuditResult"
        />
        <LogTimeFilter
          ref="timeFilter"
          kind="audit"
          :filter="auditFilter"
          @change="selectAuditTimeRange"
          @done="close(true)"
        />
      </template>

      <template #actions>
        <BaseButton
          type="button"
          variant="ghost"
          class="log-refresh"
          :loading="auditLoading"
          :aria-label="t('common.refresh')"
          :title="t('common.refresh')"
          data-testid="audit-refresh-btn"
          @click="loadAuditLogs(auditPage)"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <template #more>
        <ListMoreMenu :items="moreItems" @select="selectMore" />
      </template>
    </FilterToolbar>

    <ConfirmDialog
      v-model="confirmClearAudit"
      :title="t('logs.clearAuditTitle')"
      :message="t('logs.clearAuditAll')"
      :confirm-text="t('logs.clearAuditConfirmBtn')"
      :loading="auditClearing"
      :error="clearError"
      tone="danger"
      data-test="audit-clear-dialog"
      @confirm="handleClearAuditLogs"
    />

    <BaseCallout
      v-if="auditNotice"
      tone="info"
      live
      compact
      data-testid="logs-audit-notice"
    >
      {{ auditNotice }}
    </BaseCallout>

    <BaseCallout
      v-if="auditError"
      tone="danger"
      live
      compact
      data-testid="logs-audit-error"
    >
      <span>{{ auditError }}</span>
      <span v-if="auditEvents.length"> {{ t('logs.stale') }} {{ formatLogTime(updatedAt, locale) }}</span>
      <template #actions>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="auditLoading"
          data-testid="audit-retry-btn"
          @click="loadAuditLogs(retryPage)"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <LogSummary
      compact
      :updated-at="updatedAt"
      :total="auditEvents.length"
      :page-total="auditTotal"
      :active="Boolean(auditFilter.result)"
      :auto-refresh="autoRefresh"
      @toggle-auto-refresh="emit('toggle-auto-refresh')"
    >
      <span
        v-if="auditEvents.length || auditFilter.result"
        class="logs-quick-status"
        role="group"
        :aria-label="t('logs.auditPageCounts')"
        :title="t('logs.auditPageCounts')"
      >
        <button
          v-for="pill in auditResultPills.slice(1)"
          :key="pill.value"
          class="logs-quick-chip"
          type="button"
          :aria-pressed="auditFilter.result === pill.value"
          :data-range="auditResultTone(pill.value)"
          :data-testid="'audit-quick-' + pill.value"
          @click="selectAuditResult(auditFilter.result === pill.value ? '' : pill.value)"
        >
          <span>{{ pill.label }}</span>
          <b v-if="updatedAt && (!auditFilter.result || auditFilter.result === pill.value)">{{ pageCounts.get(pill.value) || 0 }}</b>
        </button>
      </span>
    </LogSummary>

    <div
      v-if="auditEvents.length || (!auditError)"
      class="logs-table-wrap"
      tabindex="-1"
      :aria-busy="auditLoading"
    >
      <table class="logs-table logs-table--audit" data-testid="audit-logs-table">
        <colgroup>
          <col class="logs-col--audit-actor" />
          <col class="logs-col--audit-target" />
          <col class="logs-col--audit-action" />
          <col class="logs-col--audit-result" />
          <col class="logs-col--audit-time" />
        </colgroup>
        <thead>
          <tr>
            <th scope="col">{{ t('logs.colActor') }}</th>
            <th scope="col">{{ t('logs.colTarget') }}</th>
            <th scope="col">{{ t('logs.colAction') }}</th>
            <th scope="col">{{ t('logs.colResult') }}</th>
            <th scope="col">{{ t('logs.colTime') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="auditLoading && !auditEvents.length">
            <td colspan="5" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!auditLoading && !auditEvents.length">
            <td colspan="5" class="logs-empty">
              <div class="logs-empty-state">
                <span class="logs-empty-state__icon" aria-hidden="true">
                  <span :class="hasAuditFilters ? 'i-ph-magnifying-glass' : 'i-ph-clock-counter-clockwise'"></span>
                </span>
                <span class="logs-empty-state__title">{{ hasAuditFilters ? t('logs.emptyAuditFiltered') : t('logs.emptyAudit') }}</span>
                <p class="logs-empty-state__hint">{{ fixedWindow.until ? t('logs.emptyWindow') : t(hasAuditFilters ? 'logs.emptyFilteredHint' : 'logs.emptyAuditHint') }}</p>
                <BaseButton
                  v-if="hasAuditFilters"
                  type="button"
                  variant="secondary"
                  size="sm"
                  data-testid="audit-empty-clear-filters-btn"
                  @click="resetAuditFilters"
                >
                  {{ t('logs.clearFiltersBtn') }}
                </BaseButton>
              </div>
            </td>
          </tr>
          <tr
            v-for="(ev, idx) in auditEvents"
            :key="ev.id"
            class="logs-row"
            :data-row-tone="auditResultTone(ev.result)"
            tabindex="0"
            aria-haspopup="dialog"
            data-testid="audit-log-row"
            @click="inspectRow($event, ev, idx)"
            @keydown.enter="inspectRow($event, ev, idx)"
            @keydown.space="inspectRow($event, ev, idx)"
          >
            <td class="logs-actor" :title="ev.actor_id || t('common.unknown')">
              <LogMatch :value="ev.actor_id || t('common.unknown')" :query="auditFilter.q" />
            </td>
            <td class="logs-audit-target-cell">
              <a
                v-if="resolveAuditServiceId(ev)"
                class="logs-service-link"
                :href="resolveServiceHref(router, resolveAuditServiceId(ev), fixedWindow)"
                :title="auditServiceTooltip(ev)"
                data-testid="audit-service-link"
                @click="handleServiceLinkClick($event, resolveAuditServiceId(ev))"
              ><LogMatch :value="formatAuditServiceLabel(ev)" :query="auditFilter.q" /></a>
              <span v-else class="logs-mono"><LogMatch :value="formatAuditTarget(ev)" :query="auditFilter.q" breakable /></span>
            </td>
            <td class="logs-mono logs-action-cell"><LogMatch :value="ev.action" :query="auditFilter.q" breakable /></td>
            <td class="logs-result" :data-tone="auditResultTone(ev.result)">
              <span
                class="logs-status-pill"
                :data-tone="auditResultTone(ev.result)"
                data-testid="audit-result-badge"
              >{{ formatAuditResultLabel(ev.result, t) }}</span>
            </td>
            <td class="logs-time-cell" :title="formatLogTime(ev.created_at, locale)">
              {{ shortLogTime(ev.created_at) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <LogPagination
      kind="audit"
      :total="auditTotal"
      :page="auditPage"
      :page-size="auditPageSize"
      :busy="auditLoading"
      @size="handleAuditPageSizeChange"
      @page="loadAuditLogs"
    />

    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="audit"
      :entry="localDrawerEntry"
      :keyword="auditFilter.q"
      :index="localDrawerIndex"
      :total="auditEvents.length"
      :service-label="localDrawerServiceLabel"
      @prev="stepLocalDrawer(-1)"
      @next="stepLocalDrawer(1)"
    />
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { countBy } from './logInsights.js'
import { useLogView } from './useLogView.js'
import { checkLogResponse, queryFailure } from './logScope.js'
import LogTimeFilter from './LogTimeFilter.vue'
import LogFilterChoices from './LogFilterChoices.vue'
import LogPagination from './LogPagination.vue'
import BaseButton from '../base/BaseButton.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import LogMatch from './LogMatch.vue'
import LogSummary from './LogSummary.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import { clearAuditEvents, fetchAuditEventsPage } from '../../api/access'
import { useI18n } from '../../i18n'
import {
  auditResultTone,
  autoRefreshItems,
  formatAuditResultLabel,
  formatAuditTarget,
  formatLogTime,
  shortLogTime,
  shouldInspectRow,
  logTimeLabel,
  logFilterChip,
  navigateToService,
  resolveAuditServiceId,
  resolveServiceHref
} from './logHelpers.js'

const { locale, t } = useI18n()
const router = useRouter()

const toolbar = ref(null)
const timeFilter = ref(null)

const props = defineProps({
  savedView: { type: Object, default: null },
  initialTime: { type: Object, default: () => ({}) },
  initialTarget: { type: Object, default: () => ({}) },
  serviceMap: { type: Object, default: () => new Map() },
  embedded: { type: Boolean, default: false },
  // Auto-refresh state owned by the Logs page; empty when it is not offered.
  autoRefresh: { type: String, default: '' },
  manageDrawer: { type: Boolean, default: true }
})

const emit = defineEmits(['inspect', 'poll-pause', 'toggle-auto-refresh'])

let auditRequestSeq = 0

const {
  filter: auditFilter,
  page: auditPage,
  pageSize: auditPageSize,
  originalTime, timeWindow, captureView, fixedWindow
} = useLogView(props, {
  targetKind: props.initialTarget.kind || '',
  targetId: props.initialTarget.id || '',
  result: ''
})

const auditEvents = ref([])
const pageCounts = computed(() => countBy(auditEvents.value, 'result'))
const clearError = ref('')
const retryPage = ref(1)
const auditTotal = ref(0)
const auditLoading = ref(false)
const auditClearing = ref(false)
const confirmClearAudit = ref(false)
const auditNotice = ref('')
const auditError = ref('')

const localDrawerOpen = ref(false)
const localDrawerIndex = ref(-1)

const hasAuditFilters = computed(() =>
  Boolean(
    auditFilter.targetKind ||
    auditFilter.result ||
    auditFilter.timeRange ||
    (auditFilter.timeRange === 'custom' && (auditFilter.since || auditFilter.until)) ||
    auditFilter.q
  )
)

const auditKindOptions = computed(() => [
  { value: '', label: t('logs.allResources') },
  { value: 'service', label: t('logs.kindService') },
  { value: 'certificate', label: t('logs.kindCert') },
  { value: 'relay_listener', label: t('logs.kindRelay') },
  { value: 'egress_profile', label: t('logs.kindEgress') },
  { value: 'agent', label: t('logs.kindAgent') },
  { value: 'alert_channel', label: t('logs.kindAlertChannel') },
  { value: 'alert_delivery', label: t('logs.kindAlertDelivery') },
  { value: 'plugin', label: t('logs.kindPlugin') },
  { value: 'pki', label: t('logs.kindPki') },
  { value: 'system', label: t('logs.kindSystem') },
  { value: 'http_rule', label: t('logs.legacyKindHttpRule') },
  { value: 'l4_rule', label: t('logs.legacyKindL4Rule') }
])

const auditResultPills = computed(() => [
  { key: 'all', value: '', label: t('logs.resultAll') },
  { key: 'succeeded', value: 'succeeded', label: t('common.succeeded') },
  { key: 'failed', value: 'failed', label: t('common.failed') },
  { key: 'denied', value: 'denied', label: t('common.denied') }
])

function lookupServiceName(serviceId) {
  if (!serviceId) return ''
  const map = props.serviceMap
  if (map instanceof Map) {
    return map.get(String(serviceId))?.name || ''
  }
  return ''
}

function formatAuditServiceLabel(ev) {
  const sid = resolveAuditServiceId(ev)
  if (!sid) return formatAuditTarget(ev)
  const name = lookupServiceName(sid)
  if (name) return `${name} (#${sid})`
  return t('logs.serviceUnknown', { id: sid })
}

function auditServiceTooltip(ev) {
  const label = formatAuditServiceLabel(ev)
  return [label, formatAuditTarget(ev), t('logs.openServiceHint')].join(' · ')
}

const localDrawerEntry = computed(() => (
  localDrawerIndex.value >= 0 ? auditEvents.value[localDrawerIndex.value] || null : null
))

const localDrawerServiceLabel = computed(() => {
  if (!localDrawerEntry.value) return ''
  const sid = resolveAuditServiceId(localDrawerEntry.value)
  return sid ? lookupServiceName(sid) : ''
})

watch(localDrawerOpen, (open) => {
  if (!open) localDrawerIndex.value = -1
})

watch(auditEvents, (list) => {
  if (!localDrawerOpen.value) return
  if (!list.length) {
    localDrawerOpen.value = false
    localDrawerIndex.value = -1
  } else if (localDrawerIndex.value >= list.length) {
    localDrawerIndex.value = list.length - 1
  }
})

function stepLocalDrawer(delta) {
  const next = localDrawerIndex.value + delta
  if (next >= 0 && next < auditEvents.value.length) {
    localDrawerIndex.value = next
  }
}

function handleServiceLinkClick(event, serviceId) {
  navigateToService(router, event, serviceId, fixedWindow.value)
}

function inspectRow(event, ev, idx) {
  if (shouldInspectRow(event)) handleInspect(ev, idx)
}

function handleInspect(ev, idx = -1) {
  const resolvedIdx = idx >= 0 ? idx : auditEvents.value.indexOf(ev)
  const sid = resolveAuditServiceId(ev)
  const serviceLabel = sid ? lookupServiceName(sid) : ''
  if (props.manageDrawer) {
    localDrawerIndex.value = resolvedIdx >= 0 ? resolvedIdx : 0
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'audit',
      entry: ev,
      index: resolvedIdx,
      entries: auditEvents.value,
      serviceLabel,
      agentName: '',
      resolveServiceLabel: (item) => {
        const id = resolveAuditServiceId(item)
        return id ? lookupServiceName(id) : ''
      }
    })
  }
}

function handleAuditKindChange(nextVal) {
  if (nextVal !== auditFilter.targetKind) auditFilter.targetId = ''
  auditFilter.targetKind = String(nextVal || '')
  loadAuditLogs(1)
}

function selectAuditResult(nextVal) {
  auditFilter.result = nextVal
  loadAuditLogs(1)
}

function selectAuditTimeRange(timeRange, since = '', until = '') {
  Object.assign(auditFilter, { timeRange, since, until })
  loadAuditLogs()
}

const auditChips = computed(() => {
  const chips = []
  if (auditFilter.targetKind && (!auditFilter.targetId || auditFilter.targetId !== props.initialTarget.id)) {
    const option = auditKindOptions.value.find((item) => item.value === auditFilter.targetKind)
    const target = auditFilter.targetId ? ' #' + auditFilter.targetId : ''
    chips.push(logFilterChip(t, 'kind', t('logs.resourceKindLabel'), (option?.label || auditFilter.targetKind) + target))
  }
  if (auditFilter.result) {
    const pill = auditResultPills.value.find((item) => item.value === auditFilter.result)
    chips.push(logFilterChip(t, 'result', t('logs.resultLabel'), pill?.label || auditFilter.result))
  }
  if (auditFilter.timeRange && (props.manageDrawer || !originalTime.value || !props.initialTime?.since)) {
    chips.push(logFilterChip(t, 'time', t('logs.timeRangeLabel'), logTimeLabel(t, auditFilter)))
  }
  return chips
})

let searchTimer = null

function clearSearchTimer() {
  if (searchTimer !== null) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
}

// Keyword search applies after a short pause (or immediately when cleared).
function handleAuditSearch(value) {
  auditFilter.q = String(value || '').trim() ? String(value) : ''
  clearSearchTimer()
  if (!auditFilter.q) {
    loadAuditLogs(1)
    return
  }
  searchTimer = setTimeout(() => {
    searchTimer = null
    loadAuditLogs(1)
  }, 400)
}

function removeAuditChip(key) {
  if (key === 'kind') handleAuditKindChange('')
  else if (key === 'result') selectAuditResult('')
  else if (key === 'time') selectAuditTimeRange('')
}

function handleAuditPageSizeChange(val) {
  auditPageSize.value = Number(val) || 50
  loadAuditLogs(1)
}

function resetAuditFilters() {
  auditFilter.targetKind = props.initialTarget.kind || ''
  auditFilter.targetId = props.initialTarget.id || ''
  auditFilter.result = ''
  auditFilter.timeRange = ''
  auditFilter.since = ''
  auditFilter.until = ''
  auditFilter.q = ''
  loadAuditLogs(1)
}

const updatedAt = ref(0)
function clearSample() {
  updatedAt.value = 0
  auditEvents.value = []
  auditTotal.value = 0
}

let lastQuery = ''
async function loadAuditLogs(targetPage = 1, { fromPoll = false, afterClear = false } = {}) {
  if (auditClearing.value && !afterClear) return
  if (fromPoll && (searchTimer !== null || confirmClearAudit.value)) return
  clearSearchTimer()
  if (!afterClear) auditNotice.value = ''
  const query = JSON.stringify([auditFilter, auditPageSize.value])
  if (lastQuery !== query) {
    clearSample()
    if (lastQuery) {
      auditPage.value = 1
      targetPage = 1
    }
    lastQuery = query
  }
  const seq = ++auditRequestSeq
  const nextPage = Number.isFinite(Number(targetPage)) && Number(targetPage) >= 1 ? Math.floor(Number(targetPage)) : 1
  retryPage.value = nextPage
  auditLoading.value = true
  auditError.value = ''
  try {
    const { since, until } = timeWindow()
    const page = await fetchAuditEventsPage({
      target_kind: auditFilter.targetKind,
      target_id: auditFilter.targetId,
      result: auditFilter.result,
      q: String(auditFilter.q || '').trim(),
      since,
      until,
      limit: auditPageSize.value,
      page: nextPage
    })
    if (seq !== auditRequestSeq) return
    checkLogResponse(page, {
      ...fixedWindow.value,
      matches: auditFilter.targetId
        ? event => event?.target_kind === auditFilter.targetKind && String(event.target_id) === auditFilter.targetId
        : null
    })
    const nextEvents = Array.isArray(page.audit_events) ? page.audit_events : []
    const nextTotal = Number(page.total ?? nextEvents.length)
    const maxPages = Math.max(1, Math.ceil(nextTotal / auditPageSize.value))
    if (nextTotal > 0 && nextPage > maxPages) {
      return loadAuditLogs(maxPages, { fromPoll, afterClear })
    }
    updatedAt.value = Date.now()
    auditEvents.value = nextEvents
    auditPage.value = nextTotal === 0 ? 1 : nextPage
    auditTotal.value = nextTotal
  } catch (err) {
    if (seq !== auditRequestSeq) return
    const failure = queryFailure(err, t, 'logs.errorQueryAudit')
    if (failure.discard) clearSample()
    auditError.value = failure.message
    emit('poll-pause')
  } finally {
    if (seq === auditRequestSeq) {
      auditLoading.value = false
    }
  }
}

const moreItems = computed(() => [
  ...autoRefreshItems(t, props.autoRefresh),
  {
    id: 'clear',
    label: t('logs.clearAuditBtn'),
    icon: 'i-ph-trash',
    danger: true,
    disabled: auditLoading.value || auditClearing.value || !auditTotal.value
  }
])

function selectMore(id) {
  if (id === 'clear') openClearDialog()
  else emit('toggle-auto-refresh')
}

function openClearDialog() {
  if (auditClearing.value || auditLoading.value || !auditTotal.value) return
  clearError.value = ''
  confirmClearAudit.value = true
}

async function handleClearAuditLogs() {
  if (!confirmClearAudit.value || auditClearing.value || auditLoading.value) return
  clearSearchTimer()
  const request = ++auditRequestSeq
  auditClearing.value = true
  clearError.value = ''
  auditNotice.value = ''
  try {
    const res = await clearAuditEvents()
    if (request !== auditRequestSeq) return
    updatedAt.value = 0
    auditEvents.value = []
    auditPage.value = 1
    auditTotal.value = 0
    auditNotice.value = t('logs.clearAuditSuccess', { deleted: res.deleted })
    confirmClearAudit.value = false
    await loadAuditLogs(1, { afterClear: true })
  } catch (err) {
    clearError.value = err?.response?.data?.message || err?.message || t('logs.errorClearAudit')
  } finally {
    auditClearing.value = false
  }
}

onMounted(() => {
  loadAuditLogs(auditPage.value)
})

onBeforeUnmount(() => {
  auditRequestSeq++
  clearSearchTimer()
})

defineExpose({
  originalTime,
  keyword: computed(() => auditFilter.q.trim()),
  captureView,
  pollBlocked: computed(() => toolbar.value?.isOpen || confirmClearAudit.value || auditClearing.value),
  refresh: (options = {}) => loadAuditLogs(auditPage.value, options),
  resetFilters: resetAuditFilters,
  loading: auditLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
