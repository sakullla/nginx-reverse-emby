<template>
  <div class="logs-page">
    <div class="logs-page__header">
      <div>
        <h1 class="logs-page__title">{{ t('logs.title') }}</h1>
        <p class="logs-page__desc">{{ t('logs.desc') }}</p>
      </div>
    </div>

    <div class="logs-tabs" role="tablist" :aria-label="t('logs.tabsAria')">
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'access' }"
        :aria-selected="activeTab === 'access' ? 'true' : 'false'"
        data-testid="logs-tab-access"
        @click="selectTab('access')"
      >
        {{ t('logs.tabAccess') }}
      </button>
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'audit' }"
        :aria-selected="activeTab === 'audit' ? 'true' : 'false'"
        data-testid="logs-tab-audit"
        @click="selectTab('audit')"
      >
        {{ t('logs.tabAudit') }}
      </button>
    </div>

    <!-- Access Logs Panel -->
    <section v-if="activeTab === 'access'" class="logs-panel" data-testid="logs-panel-access">
      <form class="logs-toolbar" @submit.prevent="loadAccessLogs">
        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.agentLabel') }}</span>
          <select v-model="accessFilter.agentId" class="logs-input" data-testid="access-filter-agent" @change="loadAccessLogs">
            <option v-if="!agents.length" value="">{{ t('logs.noAgents') }}</option>
            <option v-for="item in agents" :key="item.id" :value="item.id">
              {{ item.name || item.id }} ({{ isAgentOnline(item) ? t('common.online') : t('common.offline') }})
            </option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.protocolLabel') }}</span>
          <select v-model="accessFilter.protocol" class="logs-input" data-testid="access-filter-protocol" @change="loadAccessLogs">
            <option value="">{{ t('logs.allProtocols') }}</option>
            <option value="http">{{ t('logs.httpProtocol') }}</option>
            <option value="l4">{{ t('logs.l4Protocol') }}</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.statusLabel') }}</span>
          <select v-model="accessFilter.statusClass" class="logs-input" data-testid="access-filter-status" @change="loadAccessLogs">
            <option value="">{{ t('common.allStatus') }}</option>
            <option value="2xx">2xx</option>
            <option value="3xx">3xx</option>
            <option value="4xx">4xx</option>
            <option value="5xx">5xx</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.timeRangeLabel') }}</span>
          <select v-model="accessFilter.timeRange" class="logs-input" data-testid="access-filter-time-range" @change="loadAccessLogs">
            <option value="">{{ t('logs.allTime') }}</option>
            <option value="15m">{{ t('logs.last15m') }}</option>
            <option value="1h">{{ t('logs.last1h') }}</option>
            <option value="6h">{{ t('logs.last6h') }}</option>
            <option value="24h">{{ t('logs.last24h') }}</option>
            <option value="custom">{{ t('logs.customTime') }}</option>
          </select>
        </label>

        <template v-if="accessFilter.timeRange === 'custom'">
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="accessFilter.since"
              type="datetime-local"
              class="logs-input"
              data-testid="access-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="accessFilter.until"
              type="datetime-local"
              class="logs-input"
              data-testid="access-filter-until"
            />
          </label>
        </template>

        <label class="logs-field logs-field--narrow">
          <span class="logs-field__label">{{ t('logs.ruleIdLabel') }}</span>
          <input
            v-model.trim="accessFilter.ruleId"
            type="text"
            inputmode="numeric"
            class="logs-input"
            :placeholder="t('logs.ruleIdPlaceholder')"
            data-testid="access-filter-rule"
          />
        </label>

        <label class="logs-field logs-field--grow">
          <span class="logs-field__label">{{ t('logs.keywordLabel') }}</span>
          <input
            v-model.trim="accessFilter.q"
            type="search"
            class="logs-input"
            :placeholder="t('logs.accessKeywordPlaceholder')"
            data-testid="access-filter-q"
          />
        </label>

        <div class="logs-toolbar__actions">
          <button type="submit" class="logs-btn logs-btn--primary" :disabled="accessLoading" data-testid="access-refresh-btn">
            {{ accessLoading ? t('common.querying') : t('common.refresh') }}
          </button>
        </div>
      </form>

      <div v-if="accessOfflineNotice" class="logs-banner logs-banner--warn" role="status" data-testid="logs-agent-offline">
        <strong>{{ t('logs.offlinePrefix') }}</strong>{{ accessOfflineNotice }}
      </div>
      <div v-else-if="accessError" class="logs-banner logs-banner--error" role="alert" data-testid="logs-access-error">
        {{ accessError }}
      </div>
      <div v-else-if="accessLogEnabled === false" class="logs-banner logs-banner--warn" role="status" data-testid="logs-access-disabled">
        <strong>{{ t('logs.accessDisabledTitle') }}</strong>{{ t('logs.accessDisabledDesc') }}
      </div>

      <div class="logs-table-wrap">
        <table class="logs-table" data-testid="access-logs-table">
          <thead>
            <tr>
              <th>{{ t('logs.colTime') }}</th>
              <th>{{ t('logs.colProtocol') }}</th>
              <th>{{ t('logs.colRule') }}</th>
              <th>{{ t('logs.colClientIp') }}</th>
              <th>{{ t('logs.colRequestTarget') }}</th>
              <th>{{ t('logs.colUpstream') }}</th>
              <th>{{ t('logs.colStatusResult') }}</th>
              <th>{{ t('logs.colDuration') }}</th>
              <th>{{ t('logs.colTraffic') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!accessLoading && !accessEntries.length">
              <td colspan="9" class="logs-empty">{{ t('logs.emptyAccess') }}</td>
            </tr>
            <tr v-for="(entry, idx) in accessEntries" :key="`${entry.timestamp}-${idx}`">
              <td class="logs-mono logs-nowrap">{{ formatTime(entry.timestamp) }}</td>
              <td><BaseBadge tone="neutral" size="sm">{{ (entry.protocol || 'http').toUpperCase() }}</BaseBadge></td>
              <td class="logs-mono">{{ entry.rule_id ? `#${entry.rule_id}` : '—' }}</td>
              <td class="logs-mono logs-nowrap">{{ entry.client_ip || '—' }}</td>
              <td class="logs-target">
                <div class="logs-target__main">
                  <span v-if="entry.method" class="logs-method">{{ entry.method }}</span>
                  <span class="logs-mono">{{ formatAccessTarget(entry) }}</span>
                </div>
                <div v-if="entry.error" class="logs-target__err">{{ entry.error }}</div>
              </td>
              <td class="logs-mono logs-upstream" :title="entry.upstream || ''">{{ entry.upstream || '—' }}</td>
              <td class="logs-nowrap">
                <BaseBadge :tone="accessStatusTone(entry)" size="sm">
                  {{ entry.status ? `${entry.status}` : (entry.outcome || 'ok') }}
                </BaseBadge>
              </td>
              <td class="logs-mono logs-nowrap">{{ entry.duration_ms != null ? `${entry.duration_ms} ms` : '—' }}</td>
              <td class="logs-mono logs-nowrap">{{ formatBytePair(entry.bytes_in, entry.bytes_out) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- Audit Logs Panel -->
    <section v-else class="logs-panel" data-testid="logs-panel-audit">
      <form class="logs-toolbar" @submit.prevent="loadAuditLogs(false)">
        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.resourceKindLabel') }}</span>
          <select v-model="auditFilter.targetKind" class="logs-input" data-testid="audit-filter-kind" @change="loadAuditLogs(false)">
            <option value="">{{ t('logs.allResources') }}</option>
            <option value="http_rule">{{ t('logs.kindHttpRule') }}</option>
            <option value="l4_rule">{{ t('logs.kindL4Rule') }}</option>
            <option value="service">{{ t('logs.kindService') }}</option>
            <option value="certificate">{{ t('logs.kindCert') }}</option>
            <option value="relay_listener">{{ t('logs.kindRelay') }}</option>
            <option value="egress_profile">{{ t('logs.kindEgress') }}</option>
            <option value="agent">{{ t('logs.kindAgent') }}</option>
            <option value="alert_channel">{{ t('logs.kindAlertChannel') }}</option>
            <option value="plugin">{{ t('logs.kindPlugin') }}</option>
            <option value="system">{{ t('logs.kindSystem') }}</option>
            <option value="pki">{{ t('logs.kindPki') }}</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.resultLabel') }}</span>
          <select v-model="auditFilter.result" class="logs-input" data-testid="audit-filter-result" @change="loadAuditLogs(false)">
            <option value="">{{ t('common.allResults') }}</option>
            <option value="succeeded">{{ t('common.succeeded') }}</option>
            <option value="failed">{{ t('common.failed') }}</option>
            <option value="denied">{{ t('common.denied') }}</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">{{ t('logs.timeRangeLabel') }}</span>
          <select v-model="auditFilter.timeRange" class="logs-input" data-testid="audit-filter-time-range" @change="loadAuditLogs(false)">
            <option value="">{{ t('logs.allTime') }}</option>
            <option value="15m">{{ t('logs.last15m') }}</option>
            <option value="1h">{{ t('logs.last1h') }}</option>
            <option value="6h">{{ t('logs.last6h') }}</option>
            <option value="24h">{{ t('logs.last24h') }}</option>
            <option value="custom">{{ t('logs.customTime') }}</option>
          </select>
        </label>

        <template v-if="auditFilter.timeRange === 'custom'">
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="auditFilter.since"
              type="datetime-local"
              class="logs-input"
              data-testid="audit-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="auditFilter.until"
              type="datetime-local"
              class="logs-input"
              data-testid="audit-filter-until"
            />
          </label>
        </template>

        <label class="logs-field logs-field--grow">
          <span class="logs-field__label">{{ t('logs.auditKeywordLabel') }}</span>
          <input
            v-model.trim="auditFilter.q"
            type="search"
            class="logs-input"
            :placeholder="t('logs.auditKeywordPlaceholder')"
            data-testid="audit-filter-q"
          />
        </label>

        <div class="logs-toolbar__actions">
          <button type="submit" class="logs-btn logs-btn--primary" :disabled="auditLoading" data-testid="audit-refresh-btn">
            {{ auditLoading ? t('common.querying') : t('common.refresh') }}
          </button>
        </div>
      </form>

      <div v-if="auditError" class="logs-banner logs-banner--error" role="alert" data-testid="logs-audit-error">
        {{ auditError }}
      </div>

      <div class="logs-table-wrap">
        <table class="logs-table" data-testid="audit-logs-table">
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
            <tr v-if="!auditLoading && !auditEvents.length">
              <td colspan="6" class="logs-empty">{{ t('logs.emptyAudit') }}</td>
            </tr>
            <tr v-for="ev in auditEvents" :key="ev.id">
              <td class="logs-mono logs-nowrap">{{ formatTime(ev.created_at) }}</td>
              <td class="logs-mono logs-nowrap">{{ ev.actor_id || 'bootstrap' }}</td>
              <td class="logs-mono">{{ ev.action }}</td>
              <td class="logs-mono">{{ formatAuditTarget(ev) }}</td>
              <td class="logs-nowrap">
                <BaseBadge :tone="auditResultTone(ev.result)" size="sm">{{ ev.result || 'unknown' }}</BaseBadge>
              </td>
              <td class="logs-meta-cell">
                <code class="logs-meta-code">{{ formatMetadata(ev.metadata) }}</code>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="auditHasMore" class="logs-pagination">
        <button
          type="button"
          class="logs-btn"
          :disabled="auditLoading"
          data-testid="audit-load-more-btn"
          @click="loadAuditLogs(true)"
        >
          {{ auditLoading ? t('common.loading') : t('logs.loadMore', { shown: auditEvents.length, total: auditTotal }) }}
        </button>
      </div>
    </section>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseBadge from '../components/base/BaseBadge.vue'
import { fetchAgents } from '../api'
import { fetchAgentAccessLogs } from '../api/logs'
import { fetchAuditEventsPage } from '../api/access'
import { getAgentStatus } from '../utils/agentHelpers.js'
import { useI18n } from '../i18n'

const { locale, t } = useI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['access', 'audit'])
function normalizeTab(raw) {
  const val = Array.isArray(raw) ? raw[0] : raw
  return VALID_TABS.has(val) ? val : 'access'
}

const PRESET_MS = {
  '15m': 15 * 60 * 1000,
  '1h': 60 * 60 * 1000,
  '6h': 6 * 60 * 60 * 1000,
  '24h': 24 * 60 * 60 * 1000
}

function toRFC3339(raw) {
  const val = String(raw || '').trim()
  if (!val) return ''
  const parsed = new Date(val)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toISOString()
}

function resolveTimeWindow(filter) {
  const preset = String(filter?.timeRange || '').trim()
  if (!preset) return { since: '', until: '' }
  if (preset === 'custom') {
    return {
      since: toRFC3339(filter.since),
      until: toRFC3339(filter.until)
    }
  }
  const offsetMs = PRESET_MS[preset]
  if (!offsetMs) return { since: '', until: '' }
  const now = new Date()
  return {
    since: new Date(now.getTime() - offsetMs).toISOString(),
    until: now.toISOString()
  }
}

const activeTab = ref(normalizeTab(route.query?.tab))
const agents = ref([])

const accessFilter = reactive({
  agentId: '',
  protocol: '',
  statusClass: '',
  timeRange: '',
  since: '',
  until: '',
  ruleId: '',
  q: ''
})
const accessEntries = ref([])
const accessLogEnabled = ref(true)
const accessLoading = ref(false)
const accessError = ref('')
const accessOfflineNotice = ref('')

const auditFilter = reactive({
  targetKind: '',
  result: '',
  timeRange: '',
  since: '',
  until: '',
  q: ''
})
const auditEvents = ref([])
const auditNextCursor = ref('')
const auditHasMore = ref(false)
const auditTotal = ref(0)
const auditLoading = ref(false)
const auditError = ref('')

function isAgentOnline(agent) {
  return getAgentStatus(agent) === 'online'
}

function selectTab(tab) {
  const next = normalizeTab(tab)
  activeTab.value = next
  router?.replace?.({ query: { ...route.query, tab: next } }).catch?.(() => {})
  if (next === 'audit' && auditEvents.value.length === 0) {
    loadAuditLogs(false)
  } else if (next === 'access' && accessFilter.agentId && accessEntries.value.length === 0) {
    loadAccessLogs()
  }
}

watch(
  () => route.query?.tab,
  (next) => {
    const normalized = normalizeTab(next)
    if (activeTab.value !== normalized) {
      activeTab.value = normalized
    }
  }
)

async function loadAgents() {
  try {
    const list = await fetchAgents()
    agents.value = Array.isArray(list) ? list : []
    if (!accessFilter.agentId && agents.value.length > 0) {
      const preferred =
        agents.value.find((a) => a.is_local) ||
        agents.value.find((a) => isAgentOnline(a)) ||
        agents.value[0]
      accessFilter.agentId = preferred?.id || ''
    }
  } catch (err) {
    accessError.value = err?.message || t('logs.errorLoadAgents')
  }
}

async function loadAccessLogs() {
  if (!accessFilter.agentId) {
    accessEntries.value = []
    return
  }
  accessLoading.value = true
  accessError.value = ''
  accessOfflineNotice.value = ''
  accessLogEnabled.value = true

  const selected = agents.value.find((a) => a.id === accessFilter.agentId)
  if (selected && !selected.is_local && !isAgentOnline(selected)) {
    accessEntries.value = []
    accessOfflineNotice.value = t('logs.errorAgentOfflineDetail', { name: selected.name || selected.id })
    accessLoading.value = false
    return
  }

  try {
    const { since, until } = resolveTimeWindow(accessFilter)
    const res = await fetchAgentAccessLogs(accessFilter.agentId, {
      protocol: accessFilter.protocol,
      status_class: accessFilter.statusClass,
      rule_id: accessFilter.ruleId,
      q: accessFilter.q,
      since,
      until,
      limit: 200
    })
    accessEntries.value = res.entries || []
    accessLogEnabled.value = res.enabled !== false
  } catch (err) {
    accessEntries.value = []
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      accessOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineFallback')
    } else {
      accessError.value = err?.serverMessage || err?.message || t('logs.errorQueryAccess')
    }
  } finally {
    accessLoading.value = false
  }
}

async function loadAuditLogs(append = false) {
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
      limit: 50,
      cursor: append ? auditNextCursor.value : ''
    })
    if (append) {
      auditEvents.value = [...auditEvents.value, ...(page.audit_events || [])]
    } else {
      auditEvents.value = page.audit_events || []
    }
    auditNextCursor.value = page.next_cursor || ''
    auditHasMore.value = Boolean(page.has_more)
    auditTotal.value = Number(page.total || auditEvents.value.length)
  } catch (err) {
    auditError.value = err?.response?.data?.message || err?.message || t('logs.errorQueryAudit')
  } finally {
    auditLoading.value = false
  }
}

function formatTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  return date.toLocaleString(locale.value)
}

function formatAccessTarget(entry) {
  if (entry.host && entry.path) return `${entry.host}${entry.path}`
  return entry.host || entry.path || entry.upstream || '—'
}

function formatBytePair(inBytes, outBytes) {
  const formatOne = (n) => {
    const val = Number(n || 0)
    if (val >= 1024 * 1024) return `${(val / (1024 * 1024)).toFixed(1)} MB`
    if (val >= 1024) return `${(val / 1024).toFixed(1)} KB`
    return `${val} B`
  }
  if (!inBytes && !outBytes) return '—'
  return `↓${formatOne(inBytes)} / ↑${formatOne(outBytes)}`
}

function accessStatusTone(entry) {
  const status = Number(entry.status || 0)
  if (status >= 500 || entry.outcome === 'error') return 'danger'
  if (status >= 400 || entry.outcome === 'denied' || entry.outcome === 'blocked' || entry.outcome === 'unauthorized') return 'warning'
  if (status >= 200 && status < 400) return 'success'
  return entry.outcome === 'ok' ? 'success' : 'neutral'
}

function formatAuditTarget(ev) {
  if (ev.target_kind && ev.target_id) return `${ev.target_kind}:${ev.target_id}`
  return ev.target_kind || ev.target_id || '—'
}

function auditResultTone(result) {
  const r = String(result || '').toLowerCase()
  if (r === 'succeeded' || r === 'ok' || r === 'allowed') return 'success'
  if (r === 'denied') return 'warning'
  if (r === 'failed' || r === 'error') return 'danger'
  return 'neutral'
}

function formatMetadata(meta) {
  if (!meta || typeof meta !== 'object' || Object.keys(meta).length === 0) return '—'
  try {
    const serialized = JSON.stringify(meta)
    return serialized.length > 180 ? `${serialized.slice(0, 180)}…` : serialized
  } catch {
    return '—'
  }
}

onMounted(async () => {
  await loadAgents()
  if (activeTab.value === 'audit') {
    await loadAuditLogs(false)
  } else {
    await loadAccessLogs()
  }
})
</script>

<style scoped>
.logs-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.logs-page__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.logs-page__title {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.logs-page__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.logs-tabs {
  display: inline-flex;
  gap: var(--space-1);
  padding: var(--space-1);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  align-self: flex-start;
}

.logs-tabs__item {
  border: 0;
  background: transparent;
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.logs-tabs__item--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.logs-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
}

.logs-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5);
  align-items: flex-end;
}

.logs-field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 140px;
}

.logs-field--narrow {
  min-width: 100px;
  max-width: 120px;
}

.logs-field--grow {
  flex: 1 1 220px;
}

.logs-field__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.logs-input {
  height: 2.125rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input, var(--color-bg-surface));
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
}

.logs-toolbar__actions {
  display: flex;
  gap: var(--space-2);
}

.logs-btn {
  height: 2.125rem;
  padding: 0 var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.logs-btn--primary {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: var(--color-text-on-primary, #fff);
}

.logs-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.logs-banner {
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}

.logs-banner--warn {
  background: color-mix(in srgb, var(--color-warning, #d97706) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-warning, #d97706) 35%, transparent);
  color: var(--color-text-primary);
}

.logs-banner--error {
  background: color-mix(in srgb, var(--color-danger, #dc2626) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-danger, #dc2626) 35%, transparent);
  color: var(--color-text-primary);
}

.logs-table-wrap {
  overflow-x: auto;
}

.logs-table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--text-sm);
}

.logs-table th,
.logs-table td {
  padding: var(--space-2) var(--space-2-5);
  border-bottom: 1px solid var(--color-border-subtle);
  text-align: left;
  vertical-align: top;
}

.logs-table th {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.logs-mono {
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: var(--text-xs);
}

.logs-nowrap {
  white-space: nowrap;
}

.logs-upstream {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
}

.logs-method {
  display: inline-block;
  margin-right: var(--space-1-5);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
}

.logs-target__err {
  margin-top: 2px;
  font-size: var(--text-xs);
  color: var(--color-danger, #dc2626);
}

.logs-meta-cell {
  max-width: 340px;
}

.logs-meta-code {
  display: block;
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  word-break: break-all;
}

.logs-empty {
  text-align: center;
  padding: var(--space-6) var(--space-3);
  color: var(--color-text-tertiary);
}

.logs-pagination {
  display: flex;
  justify-content: center;
  padding-top: var(--space-2);
}
</style>
