<template>
  <div class="logs-page">
    <div class="logs-page__header">
      <div>
        <h1 class="logs-page__title">日志中心</h1>
        <p class="logs-page__desc">按需查询节点代理访问日志与控制面全局操作审计记录</p>
      </div>
    </div>

    <div class="logs-tabs" role="tablist" aria-label="日志分类">
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'access' }"
        :aria-selected="activeTab === 'access' ? 'true' : 'false'"
        data-testid="logs-tab-access"
        @click="selectTab('access')"
      >
        代理访问日志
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
        全局操作审计
      </button>
    </div>

    <!-- Access Logs Panel -->
    <section v-if="activeTab === 'access'" class="logs-panel" data-testid="logs-panel-access">
      <form class="logs-toolbar" @submit.prevent="loadAccessLogs">
        <label class="logs-field">
          <span class="logs-field__label">节点</span>
          <select v-model="accessFilter.agentId" class="logs-input" data-testid="access-filter-agent" @change="loadAccessLogs">
            <option v-if="!agents.length" value="">暂无节点</option>
            <option v-for="item in agents" :key="item.id" :value="item.id">
              {{ item.name || item.id }} ({{ isAgentOnline(item) ? '在线' : '离线' }})
            </option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">协议</span>
          <select v-model="accessFilter.protocol" class="logs-input" data-testid="access-filter-protocol" @change="loadAccessLogs">
            <option value="">全部协议</option>
            <option value="http">HTTP / HTTPS</option>
            <option value="l4">L4 (TCP / UDP / SNI)</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">状态</span>
          <select v-model="accessFilter.statusClass" class="logs-input" data-testid="access-filter-status" @change="loadAccessLogs">
            <option value="">全部状态</option>
            <option value="2xx">2xx</option>
            <option value="3xx">3xx</option>
            <option value="4xx">4xx</option>
            <option value="5xx">5xx</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">时间范围</span>
          <select v-model="accessFilter.timeRange" class="logs-input" data-testid="access-filter-time-range" @change="loadAccessLogs">
            <option value="">全部时间</option>
            <option value="15m">最近 15 分钟</option>
            <option value="1h">最近 1 小时</option>
            <option value="6h">最近 6 小时</option>
            <option value="24h">最近 24 小时</option>
            <option value="custom">自定义时间</option>
          </select>
        </label>

        <template v-if="accessFilter.timeRange === 'custom'">
          <label class="logs-field">
            <span class="logs-field__label">开始时间</span>
            <input
              v-model="accessFilter.since"
              type="datetime-local"
              class="logs-input"
              data-testid="access-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">结束时间</span>
            <input
              v-model="accessFilter.until"
              type="datetime-local"
              class="logs-input"
              data-testid="access-filter-until"
            />
          </label>
        </template>

        <label class="logs-field logs-field--narrow">
          <span class="logs-field__label">规则 ID</span>
          <input
            v-model.trim="accessFilter.ruleId"
            type="text"
            inputmode="numeric"
            class="logs-input"
            placeholder="例如 12"
            data-testid="access-filter-rule"
          />
        </label>

        <label class="logs-field logs-field--grow">
          <span class="logs-field__label">关键词</span>
          <input
            v-model.trim="accessFilter.q"
            type="search"
            class="logs-input"
            placeholder="搜索域名、路径、上游、客户端 IP、错误..."
            data-testid="access-filter-q"
          />
        </label>

        <div class="logs-toolbar__actions">
          <button type="submit" class="logs-btn logs-btn--primary" :disabled="accessLoading" data-testid="access-refresh-btn">
            {{ accessLoading ? '查询中…' : '刷新' }}
          </button>
        </div>
      </form>

      <div v-if="accessOfflineNotice" class="logs-banner logs-banner--warn" role="status" data-testid="logs-agent-offline">
        <strong>节点离线：</strong>{{ accessOfflineNotice }}
      </div>
      <div v-else-if="accessError" class="logs-banner logs-banner--error" role="alert" data-testid="logs-access-error">
        {{ accessError }}
      </div>
      <div v-else-if="accessLogEnabled === false" class="logs-banner logs-banner--warn" role="status" data-testid="logs-access-disabled">
        <strong>访问日志已关闭：</strong>该节点全局已禁用代理访问日志（NRE_ACCESS_LOG_ENABLED=false），仅显式开启访问日志的规则会记录条目。
      </div>

      <div class="logs-table-wrap">
        <table class="logs-table" data-testid="access-logs-table">
          <thead>
            <tr>
              <th>时间</th>
              <th>协议</th>
              <th>规则</th>
              <th>客户端 IP</th>
              <th>请求 / 目标</th>
              <th>上游</th>
              <th>状态 / 结果</th>
              <th>耗时</th>
              <th>流量</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!accessLoading && !accessEntries.length">
              <td colspan="9" class="logs-empty">暂无匹配的代理访问日志</td>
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
          <span class="logs-field__label">资源类型</span>
          <select v-model="auditFilter.targetKind" class="logs-input" data-testid="audit-filter-kind" @change="loadAuditLogs(false)">
            <option value="">全部资源</option>
            <option value="http_rule">HTTP 规则</option>
            <option value="l4_rule">L4 规则</option>
            <option value="service">服务</option>
            <option value="certificate">公网证书</option>
            <option value="relay_listener">Relay 监听器</option>
            <option value="egress_profile">出口 Profile</option>
            <option value="agent">节点</option>
            <option value="alert_channel">告警渠道</option>
            <option value="plugin">插件</option>
            <option value="system">系统</option>
            <option value="pki">内部 PKI</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">执行结果</span>
          <select v-model="auditFilter.result" class="logs-input" data-testid="audit-filter-result" @change="loadAuditLogs(false)">
            <option value="">全部结果</option>
            <option value="succeeded">成功</option>
            <option value="failed">失败</option>
            <option value="denied">拒绝</option>
          </select>
        </label>

        <label class="logs-field">
          <span class="logs-field__label">时间范围</span>
          <select v-model="auditFilter.timeRange" class="logs-input" data-testid="audit-filter-time-range" @change="loadAuditLogs(false)">
            <option value="">全部时间</option>
            <option value="15m">最近 15 分钟</option>
            <option value="1h">最近 1 小时</option>
            <option value="6h">最近 6 小时</option>
            <option value="24h">最近 24 小时</option>
            <option value="custom">自定义时间</option>
          </select>
        </label>

        <template v-if="auditFilter.timeRange === 'custom'">
          <label class="logs-field">
            <span class="logs-field__label">开始时间</span>
            <input
              v-model="auditFilter.since"
              type="datetime-local"
              class="logs-input"
              data-testid="audit-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">结束时间</span>
            <input
              v-model="auditFilter.until"
              type="datetime-local"
              class="logs-input"
              data-testid="audit-filter-until"
            />
          </label>
        </template>

        <label class="logs-field logs-field--grow">
          <span class="logs-field__label">关键词 / 动作</span>
          <input
            v-model.trim="auditFilter.q"
            type="search"
            class="logs-input"
            placeholder="搜索动作、目标 ID、操作者、详情..."
            data-testid="audit-filter-q"
          />
        </label>

        <div class="logs-toolbar__actions">
          <button type="submit" class="logs-btn logs-btn--primary" :disabled="auditLoading" data-testid="audit-refresh-btn">
            {{ auditLoading ? '查询中…' : '刷新' }}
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
              <th>时间</th>
              <th>操作者</th>
              <th>动作</th>
              <th>目标</th>
              <th>结果</th>
              <th>详情（已脱敏）</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!auditLoading && !auditEvents.length">
              <td colspan="6" class="logs-empty">暂无匹配的全局操作审计记录</td>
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
          {{ auditLoading ? '加载中…' : `加载更多（已显示 ${auditEvents.length} / ${auditTotal}）` }}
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
    accessError.value = err?.message || '加载节点列表失败'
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
    accessOfflineNotice.value = `节点 ${selected.name || selected.id} 当前离线，无法实时拉取访问日志。`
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
      accessOfflineNotice.value = err?.serverMessage || '节点当前离线或任务通道未连接，无法拉取实时访问日志。'
    } else {
      accessError.value = err?.serverMessage || err?.message || '查询代理访问日志失败'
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
    auditError.value = err?.response?.data?.message || err?.message || '查询全局操作审计日志失败'
  } finally {
    auditLoading.value = false
  }
}

function formatTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  return date.toLocaleString()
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
