<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-audit"
  >
    <!-- Summary Metrics Strip -->
    <div class="logs-metrics" data-testid="logs-metrics-strip">
      <div class="logs-metric">
        <span class="logs-metric__label">{{ t('logs.metricTotal') }}</span>
        <strong class="logs-metric__value logs-mono">{{ auditTotal }}</strong>
      </div>
      <div class="logs-metric logs-metric--success">
        <span class="logs-metric__label">{{ t('logs.metricSucceeded') }}</span>
        <strong class="logs-metric__value logs-mono">{{ auditSucceededCount }}</strong>
      </div>
      <div class="logs-metric" :class="{ 'logs-metric--danger': auditFailureCount > 0 }">
        <span class="logs-metric__label">{{ t('logs.metricErrors') }}</span>
        <strong class="logs-metric__value logs-mono">{{ auditFailureCount }}</strong>
      </div>
      <div class="logs-metric">
        <span class="logs-metric__label">{{ t('logs.metricPage') }}</span>
        <strong class="logs-metric__value logs-mono">{{ auditPage }} / {{ auditTotalPages }}</strong>
      </div>
    </div>

    <!-- Audit Toolbar -->
    <form class="logs-toolbar" @submit.prevent="loadAuditLogs(1)">
      <div class="logs-toolbar__row">
        <div class="logs-field logs-field--compact">
          <span class="logs-field__label">{{ t('logs.resourceKindLabel') }}</span>
          <BaseSelect
            :model-value="auditFilter.targetKind"
            :options="auditKindOptions"
            :aria-label="t('logs.resourceKindLabel')"
            :placeholder="t('logs.allResources')"
            data-testid="audit-filter-kind"
            @update:model-value="handleAuditKindChange"
          />
        </div>

        <label class="logs-field logs-field--grow">
          <span class="logs-field__label">{{ t('logs.auditKeywordLabel') }}</span>
          <input
            v-model.trim="auditFilter.q"
            type="search"
            class="logs-text-input"
            :placeholder="t('logs.auditKeywordPlaceholder')"
            data-testid="audit-filter-q"
          />
        </label>

        <div class="logs-toolbar__actions">
          <BaseButton
            v-if="hasAuditFilters"
            type="button"
            variant="secondary"
            size="md"
            :disabled="auditLoading"
            data-testid="audit-reset-filters-btn"
            @click="resetAuditFilters"
          >
            {{ t('logs.resetFilters') }}
          </BaseButton>
          <BaseButton
            type="submit"
            variant="primary"
            size="md"
            :loading="auditLoading"
            data-testid="audit-refresh-btn"
          >
            {{ auditLoading ? t('common.querying') : t('common.refresh') }}
          </BaseButton>
          <BaseButton
            type="button"
            variant="danger-soft"
            size="md"
            :disabled="auditLoading || auditClearing || auditTotal === 0"
            data-testid="audit-clear-btn"
            @click="confirmClearAudit = true"
          >
            {{ auditClearing ? t('logs.clearingAudit') : t('logs.clearAuditBtn') }}
          </BaseButton>
        </div>
      </div>

      <div class="logs-toolbar__pills">
        <div class="logs-pill-group" role="group" :aria-label="t('logs.resultLabel')" data-testid="audit-filter-result">
          <span class="logs-pill-group__label">{{ t('logs.resultLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in auditResultPills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="[
                pill.tone ? `logs-pill--${pill.tone}` : null,
                { 'logs-pill--active': auditFilter.result === pill.value }
              ]"
              :aria-pressed="auditFilter.result === pill.value ? 'true' : 'false'"
              :data-testid="`audit-result-pill-${pill.key}`"
              @click="selectAuditResult(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>

        <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="audit-filter-time-range">
          <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in timeRangePills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="{ 'logs-pill--active': auditFilter.timeRange === pill.value }"
              :aria-pressed="auditFilter.timeRange === pill.value ? 'true' : 'false'"
              :data-testid="`audit-time-pill-${pill.key}`"
              @click="selectAuditTimeRange(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>
      </div>

      <div v-if="auditFilter.timeRange === 'custom'" class="logs-custom-time">
        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.startTime') }}</span>
          <input
            v-model="auditFilter.since"
            type="datetime-local"
            class="logs-text-input"
            data-testid="audit-filter-since"
          />
        </label>
        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.endTime') }}</span>
          <input
            v-model="auditFilter.until"
            type="datetime-local"
            class="logs-text-input"
            data-testid="audit-filter-until"
          />
        </label>
        <BaseButton type="submit" variant="secondary" size="sm" :disabled="auditLoading">
          {{ t('logs.applyCustomTime') }}
        </BaseButton>
      </div>
    </form>

    <!-- Audit Confirm Clear Banner -->
    <BaseCallout
      v-if="confirmClearAudit"
      tone="warning"
      compact
      role="alertdialog"
      data-testid="audit-clear-confirm-banner"
    >
      <span>{{ t('logs.clearAuditConfirm', { total: auditTotal }) }}</span>
      <template #actions>
        <BaseButton
          type="button"
          variant="danger"
          size="sm"
          :loading="auditClearing"
          data-testid="audit-clear-confirm-btn"
          @click="handleClearAuditLogs"
        >
          {{ auditClearing ? t('logs.clearingAudit') : t('logs.clearAuditConfirmBtn') }}
        </BaseButton>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="auditClearing"
          data-testid="audit-clear-cancel-btn"
          @click="confirmClearAudit = false"
        >
          {{ t('logs.clearAuditCancelBtn') }}
        </BaseButton>
      </template>
    </BaseCallout>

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
      <template #actions>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="auditLoading"
          data-testid="audit-retry-btn"
          @click="loadAuditLogs(auditPage)"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <!-- Audit Desktop Table -->
    <div class="logs-table-wrap">
      <table class="logs-table logs-table--audit" data-testid="audit-logs-table">
        <colgroup>
          <col class="logs-col--audit-time" />
          <col class="logs-col--audit-actor" />
          <col class="logs-col--audit-action" />
          <col class="logs-col--audit-target" />
          <col class="logs-col--audit-result" />
          <col class="logs-col--audit-meta" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('logs.colTime') }}</th>
            <th>{{ t('logs.colActor') }}</th>
            <th>{{ t('logs.colAction') }}</th>
            <th>{{ t('logs.colTarget') }}</th>
            <th>{{ t('logs.colResult') }}</th>
            <th>{{ t('logs.colMetadata') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="auditLoading && !auditEvents.length">
            <td colspan="6" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!auditLoading && !auditEvents.length">
            <td colspan="6" class="logs-empty">
              <div class="logs-empty-state">
                <span>{{ hasAuditFilters ? t('logs.emptyAuditFiltered') : t('logs.emptyAudit') }}</span>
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
            v-for="ev in auditEvents"
            :key="ev.id"
            class="logs-row"
            tabindex="0"
            :title="t('logs.inspectHint')"
            data-testid="audit-log-row"
            @click="handleInspect(ev)"
            @keydown.enter="handleRowKeydown($event, ev)"
            @keydown.space="handleRowKeydown($event, ev)"
          >
            <td class="logs-mono logs-time-cell logs-ellipsis" :title="formatLogTime(ev.created_at, locale)">
              {{ formatLogTime(ev.created_at, locale) }}
            </td>
            <td class="logs-mono logs-ellipsis" :title="ev.actor_id || 'bootstrap'">
              {{ ev.actor_id || 'bootstrap' }}
            </td>
            <td class="logs-mono logs-action-cell">{{ ev.action }}</td>
            <td class="logs-audit-target-cell">
              <div v-if="resolveAuditServiceId(ev)" class="logs-audit-service">
                <a
                  class="logs-service-link logs-audit-service__link"
                  :href="resolveServiceHref(router, resolveAuditServiceId(ev))"
                  :title="auditServiceTooltip(ev)"
                  data-testid="audit-service-link"
                  @click="handleServiceLinkClick($event, resolveAuditServiceId(ev))"
                >
                  <span class="logs-service-link__name">{{ formatAuditServiceLabel(ev) }}</span>
                </a>
                <span
                  v-if="isLegacyRuleAuditTarget(ev)"
                  class="logs-audit-service__legacy logs-mono"
                  :title="formatAuditTarget(ev)"
                  data-testid="audit-legacy-target"
                >
                  {{ formatAuditTarget(ev) }}
                </span>
              </div>
              <span v-else class="logs-mono">{{ formatAuditTarget(ev) }}</span>
            </td>
            <td class="logs-nowrap">
              <BaseBadge :tone="auditResultTone(ev.result)" size="sm">
                {{ formatAuditResultLabel(ev.result, t) }}
              </BaseBadge>
            </td>
            <td class="logs-meta-cell">
              <code class="logs-meta-code">{{ formatMetadataPreview(ev.metadata) }}</code>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Audit Mobile Card List -->
    <div class="logs-card-list" data-testid="audit-logs-cards">
      <div v-if="auditLoading && !auditEvents.length" class="logs-empty-card">
        {{ t('logs.loadingLogs') }}
      </div>
      <div v-else-if="!auditLoading && !auditEvents.length" class="logs-empty-card">
        <div class="logs-empty-state">
          <span>{{ hasAuditFilters ? t('logs.emptyAuditFiltered') : t('logs.emptyAudit') }}</span>
          <BaseButton
            v-if="hasAuditFilters"
            type="button"
            variant="secondary"
            size="sm"
            data-testid="audit-card-empty-clear-filters-btn"
            @click="resetAuditFilters"
          >
            {{ t('logs.clearFiltersBtn') }}
          </BaseButton>
        </div>
      </div>
      <article
        v-for="ev in auditEvents"
        :key="`audit-card-${ev.id}`"
        class="logs-card"
        tabindex="0"
        data-testid="audit-log-card"
        @click="handleInspect(ev)"
        @keydown.enter="handleRowKeydown($event, ev)"
        @keydown.space="handleRowKeydown($event, ev)"
      >
        <div class="logs-card__top">
          <div class="logs-card__badges">
            <BaseBadge :tone="auditResultTone(ev.result)" size="sm">
              {{ formatAuditResultLabel(ev.result, t) }}
            </BaseBadge>
            <span class="logs-mono logs-card__action">{{ ev.action }}</span>
          </div>
          <span class="logs-mono logs-card__time">{{ formatLogTime(ev.created_at, locale) }}</span>
        </div>
        <div class="logs-card__meta">
          <span class="logs-mono">{{ ev.actor_id || 'bootstrap' }}</span>
          <a
            v-if="resolveAuditServiceId(ev)"
            class="logs-service-link"
            :href="resolveServiceHref(router, resolveAuditServiceId(ev))"
            :title="auditServiceTooltip(ev)"
            data-testid="audit-card-service-link"
            @click="handleServiceLinkClick($event, resolveAuditServiceId(ev))"
          >
            <span class="logs-service-link__name">{{ formatAuditServiceLabel(ev) }}</span>
          </a>
          <span v-else class="logs-mono">{{ formatAuditTarget(ev) }}</span>
          <span v-if="isLegacyRuleAuditTarget(ev)" class="logs-subtext logs-mono">{{ formatAuditTarget(ev) }}</span>
        </div>
        <div v-if="ev.metadata && Object.keys(ev.metadata).length" class="logs-card__meta-box">
          <code class="logs-meta-code">{{ formatMetadataPreview(ev.metadata) }}</code>
        </div>
      </article>
    </div>

    <!-- Audit Pagination -->
    <div v-if="auditTotal > 0" class="logs-pagination" data-testid="audit-pagination">
      <span class="logs-pagination__info">
        {{ t('logs.paginationSummary', { total: auditTotal, page: auditPage, totalPages: auditTotalPages }) }}
      </span>
      <div class="logs-pagination__controls">
        <div class="logs-pagination__size">
          <span>{{ t('logs.pageSizeLabel') }}</span>
          <BaseSelect
            :model-value="auditPageSize"
            :options="AUDIT_PAGE_SIZE_OPTIONS"
            size="sm"
            :aria-label="t('logs.pageSizeLabel')"
            :placeholder="String(auditPageSize)"
            data-testid="audit-page-size"
            @update:model-value="handleAuditPageSizeChange"
          />
        </div>
        <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage <= 1" data-testid="audit-first-btn" @click="loadAuditLogs(1)">
          {{ t('logs.firstPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage <= 1" data-testid="audit-prev-btn" @click="loadAuditLogs(Math.max(1, auditPage - 1))">
          {{ t('logs.prevPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="auditLoading || (!auditHasMore && auditPage >= auditTotalPages)" data-testid="audit-next-btn" @click="loadAuditLogs(auditPage + 1)">
          {{ t('logs.nextPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage >= auditTotalPages" data-testid="audit-last-btn" @click="loadAuditLogs(auditTotalPages)">
          {{ t('logs.lastPage') }}
        </BaseButton>
      </div>
    </div>

    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="audit"
      :entry="localDrawerEntry"
      :service-label="localDrawerServiceLabel"
    />
  </section>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import { clearAuditEvents, fetchAuditEventsPage } from '../../api/access'
import { useI18n } from '../../i18n'
import {
  AUDIT_PAGE_SIZE_OPTIONS,
  auditResultTone,
  formatAuditResultLabel,
  formatAuditTarget,
  formatLogTime,
  formatMetadataPreview,
  isInteractiveEventTarget,
  isLegacyRuleAuditTarget,
  navigateToService,
  resolveAuditServiceId,
  resolveServiceHref,
  resolveTimeWindow
} from './logHelpers.js'

const { locale, t } = useI18n()
const router = useRouter()

const props = defineProps({
  serviceMap: { type: Object, default: () => new Map() },
  embedded: { type: Boolean, default: false },
  manageDrawer: { type: Boolean, default: true }
})

const emit = defineEmits(['inspect', 'poll-pause'])

let auditRequestSeq = 0

const auditFilter = reactive({
  targetKind: '',
  result: '',
  timeRange: '',
  since: '',
  until: '',
  q: ''
})

const auditEvents = ref([])
const auditPage = ref(1)
const auditPageSize = ref(50)
const auditHasMore = ref(false)
const auditTotal = ref(0)
const auditLoading = ref(false)
const auditClearing = ref(false)
const confirmClearAudit = ref(false)
const auditNotice = ref('')
const auditError = ref('')

const localDrawerOpen = ref(false)
const localDrawerEntry = ref(null)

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
  { key: 'succeeded', value: 'succeeded', label: t('common.succeeded'), tone: 'success' },
  { key: 'failed', value: 'failed', label: t('common.failed'), tone: 'danger' },
  { key: 'denied', value: 'denied', label: t('common.denied'), tone: 'warning' }
])

const timeRangePills = computed(() => [
  { key: 'all', value: '', label: t('logs.timeShortAll') },
  { key: '15m', value: '15m', label: t('logs.timeShort15m') },
  { key: '1h', value: '1h', label: t('logs.timeShort1h') },
  { key: '6h', value: '6h', label: t('logs.timeShort6h') },
  { key: '24h', value: '24h', label: t('logs.timeShort24h') },
  { key: 'custom', value: 'custom', label: t('logs.timeShortCustom') }
])

const auditTotalPages = computed(() => Math.max(1, Math.ceil(auditTotal.value / auditPageSize.value)))
const auditSucceededCount = computed(() =>
  auditEvents.value.filter((ev) => {
    const r = String(ev?.result || '').toLowerCase()
    return r === 'succeeded' || r === 'ok' || r === 'allowed'
  }).length
)
const auditFailureCount = computed(() =>
  auditEvents.value.filter((ev) => {
    const r = String(ev?.result || '').toLowerCase()
    return r === 'failed' || r === 'error' || r === 'denied'
  }).length
)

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
  return `${label} · ${t('logs.openServiceHint')}`
}

const localDrawerServiceLabel = computed(() => {
  if (!localDrawerEntry.value) return ''
  const sid = resolveAuditServiceId(localDrawerEntry.value)
  return sid ? lookupServiceName(sid) : ''
})

function handleServiceLinkClick(event, serviceId) {
  navigateToService(router, event, serviceId)
}

function handleRowKeydown(event, ev) {
  if (isInteractiveEventTarget(event?.target)) return
  event?.preventDefault?.()
  handleInspect(ev)
}

function handleInspect(ev) {
  const sid = resolveAuditServiceId(ev)
  const serviceLabel = sid ? lookupServiceName(sid) : ''
  if (props.manageDrawer) {
    localDrawerEntry.value = ev
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'audit',
      entry: ev,
      serviceLabel,
      agentName: ''
    })
  }
}

function handleAuditKindChange(nextVal) {
  auditFilter.targetKind = String(nextVal || '')
  loadAuditLogs(1)
}

function selectAuditResult(nextVal) {
  auditFilter.result = nextVal
  loadAuditLogs(1)
}

function selectAuditTimeRange(nextVal) {
  auditFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    auditFilter.since = ''
    auditFilter.until = ''
    loadAuditLogs(1)
  }
}

function handleAuditPageSizeChange(val) {
  auditPageSize.value = Number(val) || 50
  loadAuditLogs(1)
}

function resetAuditFilters() {
  auditFilter.targetKind = ''
  auditFilter.result = ''
  auditFilter.timeRange = ''
  auditFilter.since = ''
  auditFilter.until = ''
  auditFilter.q = ''
  loadAuditLogs(1)
}

async function loadAuditLogs(targetPage = 1, { fromPoll = false } = {}) {
  const seq = ++auditRequestSeq
  const nextPage = Number.isFinite(Number(targetPage)) && Number(targetPage) >= 1 ? Math.floor(Number(targetPage)) : 1
  auditLoading.value = true
  auditError.value = ''
  try {
    const { since, until } = resolveTimeWindow(auditFilter)
    const page = await fetchAuditEventsPage({
      target_kind: auditFilter.targetKind,
      result: auditFilter.result,
      q: auditFilter.q,
      since,
      until,
      limit: auditPageSize.value,
      page: nextPage
    })
    if (seq !== auditRequestSeq) return
    const nextEvents = page.audit_events || []
    const nextTotal = Number(page.total ?? nextEvents.length)
    const maxPages = Math.max(1, Math.ceil(nextTotal / auditPageSize.value))
    if (nextTotal > 0 && nextPage > maxPages) {
      auditTotal.value = nextTotal
      auditPage.value = maxPages
      return loadAuditLogs(maxPages, { fromPoll })
    }
    auditEvents.value = nextEvents
    auditPage.value = nextTotal === 0 ? 1 : nextPage
    auditHasMore.value = Boolean(page.has_more)
    auditTotal.value = nextTotal
  } catch (err) {
    if (seq !== auditRequestSeq) return
    auditError.value = err?.response?.data?.message || err?.message || t('logs.errorQueryAudit')
    emit('poll-pause')
  } finally {
    if (seq === auditRequestSeq) {
      auditLoading.value = false
    }
  }
}

async function handleClearAuditLogs() {
  auditClearing.value = true
  auditError.value = ''
  auditNotice.value = ''
  try {
    const res = await clearAuditEvents()
    confirmClearAudit.value = false
    auditNotice.value = t('logs.clearAuditSuccess', { deleted: res.deleted })
    await loadAuditLogs(1)
  } catch (err) {
    auditError.value = err?.response?.data?.message || err?.message || t('logs.errorClearAudit')
  } finally {
    auditClearing.value = false
  }
}

onMounted(() => {
  loadAuditLogs(1)
})

defineExpose({
  refresh: (options = {}) => loadAuditLogs(auditPage.value, options),
  resetFilters: resetAuditFilters,
  loading: auditLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
