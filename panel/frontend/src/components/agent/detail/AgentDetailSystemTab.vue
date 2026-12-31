<template>
  <div class="agent-system" data-testid="detail-tab-system">
    <SectionCard
      v-if="showSyncEvents"
      :title="t('agents.detail.sections.syncEvents')"
      heading-tag="h2"
      class="agent-system__sync"
      data-testid="detail-sync-events"
    >
      <template #actions>
        <span v-if="agent.last_apply_at" class="agent-system__time">{{ formatDateTime(agent.last_apply_at) }}</span>
        <span v-if="agent.last_apply_status" :class="['agent-system__status', 'is-' + syncTone]">{{ syncLabel }}</span>
      </template>
      <AgentRevisionStatus :agent="agent" :tone="syncTone" />
      <div v-if="priorAttempt" class="agent-system__prior">{{ priorAttempt }}</div>
      <p v-if="agent.last_apply_message" class="agent-system__message">{{ agent.last_apply_message }}</p>
    </SectionCard>

    <SectionCard :title="t('agents.detail.sections.systemInfo')" heading-tag="h2" data-testid="detail-system-info">
      <template v-if="!showSyncEvents && agent.last_apply_status" #actions>
        <span class="agent-system__status">{{ syncLabel }}</span>
      </template>
      <AgentRevisionStatus v-if="!showSyncEvents" :agent="agent" :tone="syncTone" />
      <div class="agent-system__groups">
        <section class="agent-system__group" data-testid="detail-system-package">
          <h3 class="agent-system__group-title">{{ t('agents.detail.system.packageTitle') }}</h3>
          <dl class="agent-system__kv">
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.version') }}</dt><dd>{{ version }}</dd></div>
            <div v-if="platform" class="agent-system__kv-row">
              <dt>{{ t('agents.detail.system.platform') }}</dt>
              <dd>{{ platform }}</dd>
            </div>
            <div v-if="packageStatus" class="agent-system__kv-row">
              <dt>{{ t('agents.detail.system.packageStatus') }}</dt>
              <dd :class="{ 'is-warning': packageStatus !== 'aligned' }">{{ packageStatusLabel }}</dd>
            </div>
          </dl>
        </section>

        <section class="agent-system__group" data-testid="detail-system-identity">
          <header class="agent-system__identity-title">
            <h3 class="agent-system__group-title">{{ t('agents.detail.system.identityTitle') }}</h3>
            <BaseButton v-if="canWrite" variant="ghost" size="sm" data-testid="detail-system-ddns" @click="$emit('ddns')">
              <span class="i-ph-globe" aria-hidden="true"></span>
              {{ t('agents.ddns.configButtonTitle') }}
            </BaseButton>
          </header>
          <dl class="agent-system__kv">
            <div class="agent-system__kv-row">
              <dt>{{ t('agents.detail.system.nodeId') }}</dt>
              <dd class="agent-system__copy">
                <code class="agent-system__mono">{{ agentId }}</code>
                <CopyButton :value="agentId" :label="t('agents.detail.system.copyValue', { name: t('agents.detail.system.nodeId') })" data-testid="detail-identity-copy-id" />
              </dd>
            </div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.role') }}</dt><dd>{{ agentModeLabel(agent.mode, t) }}</dd></div>
            <div v-if="ipv4" class="agent-system__kv-row" data-testid="detail-identity-ipv4">
              <dt>IPv4</dt>
              <dd class="agent-system__copy">
                <code class="agent-system__mono">{{ ipv4 || '—' }}</code>
                <CopyButton
                  :value="ipv4"
                  :label="t('agents.detail.metrics.copyIpv4')"
                  :success-message="t('agents.detail.metrics.copiedIpv4')"
                  data-testid="detail-identity-copy-ipv4"
                />
              </dd>
            </div>
            <div v-if="ipv6" class="agent-system__kv-row" data-testid="detail-identity-ipv6">
              <dt>IPv6</dt>
              <dd class="agent-system__copy">
                <code class="agent-system__mono">{{ ipv6 || '—' }}</code>
                <CopyButton
                  :value="ipv6"
                  :label="t('agents.detail.metrics.copyIpv6')"
                  :success-message="t('agents.detail.metrics.copiedIpv6')"
                  data-testid="detail-identity-copy-ipv6"
                />
              </dd>
            </div>
            <div v-if="agent.ddns_domain" class="agent-system__kv-row" data-testid="detail-identity-domain">
              <dt>{{ t('agents.detail.system.domain') }}</dt>
              <dd class="agent-system__copy">
                <code class="agent-system__mono">{{ agent.ddns_domain }}</code>
                <CopyButton :value="agent.ddns_domain" :label="t('agents.detail.system.copyValue', { name: t('agents.detail.system.domain') })" />
              </dd>
            </div>
            <div v-if="agent.ddns_domain && ddnsBadge.label !== '—'" class="agent-system__kv-row" data-testid="detail-identity-ddns-status">
              <dt>{{ t('agents.detail.system.ddnsStatus') }}</dt>
              <dd :class="{ 'is-danger': ddnsBadge.tone === 'danger' }">{{ ddnsBadge.label }}</dd>
            </div>
            <div v-if="agent.last_seen_at" class="agent-system__kv-row"><dt>{{ t('agents.detail.system.lastSeen') }}</dt><dd>{{ formatDateTime(agent.last_seen_at) }}</dd></div>
          </dl>
        </section>
      </div>

      <details class="agent-system__more" data-testid="detail-system-capabilities">
        <summary>{{ t('agents.detail.capabilities.title') }}<span class="i-ph-caret-down" aria-hidden="true" /></summary>
        <dl class="agent-system__kv">
          <div class="agent-system__kv-row">
            <dt>{{ t('agents.detail.capabilities.coreForwarding') }}</dt>
            <dd>{{ t('agents.detail.capabilities.supported') }}</dd>
          </div>
          <div class="agent-system__kv-row">
            <dt>{{ t('agents.detail.capabilities.wasmPolicy') }}</dt>
            <dd>{{ t('agents.detail.capabilities.supported') }}</dd>
          </div>
          <div class="agent-system__kv-row">
            <dt>{{ t('agents.detail.capabilities.processPlugin') }}</dt>
            <dd :class="{ 'is-warning': !linuxNode }">
              {{ linuxNode ? t('agents.detail.capabilities.supported') : t('agents.detail.capabilities.linuxOnly') }}
            </dd>
          </div>
          <div v-for="item in signatures" :key="item.label" class="agent-system__kv-row">
            <dt>{{ item.label }}</dt>
            <dd class="agent-system__copy">
              <code class="agent-system__mono">{{ item.value }}</code>
              <CopyButton :value="item.value" :label="t('agents.detail.system.copyValue', { name: item.label })" />
            </dd>
          </div>
        </dl>
      </details>
      <BaseCallout
        v-if="isWindowsNode"
        tone="warning"
        compact
        :title="t('agents.detail.capabilities.windowsSandboxTitle')"
        data-testid="detail-windows-sandbox-notice"
      >
        {{ t('agents.detail.capabilities.windowsSandboxDesc') }}
      </BaseCallout>
    </SectionCard>

    <SectionCard
      :title="t('agents.detail.sections.runtimeLogs')"
      heading-tag="h2"
      data-testid="detail-runtime-logs-section"
    >
      <template #actions>
        <BaseButton
          :to="{ path: '/logs', query: { tab: 'runtime', agent_id: agentId } }"
          variant="ghost"
          size="sm"
          data-testid="detail-runtime-logs-all"
        >
          {{ t('agents.detail.runtimeLogs.openFull') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <p v-if="nodeOffline" class="runtime-logs__empty" data-testid="detail-runtime-logs-offline">{{ t('agents.detail.runtimeLogs.offlineNotice') }}</p>
      <div v-else class="runtime-logs" data-testid="detail-runtime-logs-panel" :aria-busy="loading">
        <form class="runtime-logs__toolbar" @submit.prevent="loadRuntimeLogs">
          <BaseSelect
            v-model="level"
            :disabled="loading"
            class="runtime-logs__select"
            :options="levelOptions"
            :aria-label="t('agents.detail.runtimeLogs.levelAria')"
            data-testid="detail-runtime-logs-level"
            @update:model-value="loadRuntimeLogs"
          />
          <input
            v-model="keyword"
            :disabled="loading"
            type="search"
            class="input-base runtime-logs__search"
            :aria-label="t('agents.detail.runtimeLogs.searchPlaceholder')"
            :placeholder="t('agents.detail.runtimeLogs.searchPlaceholder')"
            data-testid="detail-runtime-logs-search"
          />
          <BaseButton
            type="submit"
            variant="secondary"
            :loading="loading"
            data-testid="detail-runtime-logs-refresh"
          >
            {{ fetchLabel }}
          </BaseButton>
        </form>

        <p v-if="!loaded && !loading && !offline && !error" class="runtime-logs__count">
          {{ t('agents.detail.runtimeLogs.emptyIdle') }}
        </p>
        <BaseCallout v-if="offline" tone="warning" compact data-testid="detail-runtime-logs-offline">{{ offline }}</BaseCallout>
        <BaseCallout v-else-if="error" tone="danger" compact data-testid="detail-runtime-logs-error">{{ error }}</BaseCallout>
        <p v-else-if="!logsEnabled" class="runtime-logs__empty" role="status">{{ t('agents.detail.runtimeLogs.disabled') }}</p>
        <p v-else-if="loaded && !entries.length" class="runtime-logs__empty" role="status">{{ t('agents.detail.runtimeLogs.emptyLoaded') }}</p>
        <p v-else-if="loaded" class="runtime-logs__count" role="status">
          {{ runtimeLogsSubtitle }} · {{ panelTimeZone }}
          <span v-if="hasUnappliedSearch" class="is-warning">{{ t('agents.detail.runtimeLogs.searchChanged') }}</span>
        </p>
        <div v-if="entries.length" tabindex="0" role="region" :aria-label="t('agents.detail.sections.runtimeLogs')" class="runtime-logs__list" data-testid="detail-runtime-logs-list">
          <div v-for="(entry, idx) in entries" :key="`${entry.timestamp}-${idx}`" class="runtime-logs__row">
            <time class="runtime-logs__time" :datetime="entry.timestamp" :title="formatPanelDateTime(entry.timestamp)">{{ formatLogTime(entry.timestamp) }}</time>
            <span class="runtime-logs__level" :class="'is-' + levelTone(entry.level)">{{ (entry.level || 'info').toUpperCase() }}</span>
            <span class="runtime-logs__msg">{{ entry.message }}</span>
          </div>
        </div>
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { useResourceAccess } from '../../../context/resourceAccess.js'
import AgentRevisionStatus from './AgentRevisionStatus.vue'
import { agentPlatform, agentOperatingSystem } from '../agentPresentation'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import { fetchAgentRuntimeLogs } from '../../../api/logs'
import { getAgentStatus } from '../../../utils/agentHelpers.js'
import { formatPanelDateTime, panelTimeZone } from '../../../utils/panelDateTime.js'
import BaseButton from '../../base/BaseButton.vue'
import BaseCallout from '../../base/BaseCallout.vue'
import BaseSelect from '../../base/BaseSelect.vue'
import SectionCard from '../../base/SectionCard.vue'
import CopyButton from '../../common/CopyButton.vue'
import { agentModeLabel } from '../agentEdit.js'

const props = defineProps({
  agent: { type: Object, required: true },
  agentId: { type: String, required: true },
  version: { type: String, default: '—' },
  runningSha: { type: String, default: '' },
  packageStatus: { type: String, default: '' },
  ipv4: { type: String, default: '' },
  ipv6: { type: String, default: '' },
  ddnsBadge: { type: Object, default: () => ({ tone: 'neutral', label: '—' }) },
  syncTone: { type: String, default: 'neutral' },
  syncLabel: { type: String, default: '—' },
})

defineEmits(['ddns'])
const { t, locale } = useI18n()
const { canWrite } = useResourceAccess()

const showSyncEvents = computed(() => Boolean(props.agent.last_apply_message || props.agent.last_apply_at ||
  (props.agent.last_apply_status && props.agent.last_apply_status !== 'success')))

const priorAttempt = computed(() => {
  if (props.agent.last_apply_revision == null || !props.agent.last_apply_status) return ''
  const status = props.agent.last_apply_status
  const key = 'agents.detail.sync.statusLabel.' + status
  const label = t(key) === key ? status : t(key)
  return t('agents.detail.sync.attempt', { revision: props.agent.last_apply_revision, label })
})

const packageStatusLabel = computed(() => {
  if (props.packageStatus === 'unavailable') return t('agents.detail.system.packageUnavailable')
  if (props.agent.desired_version && props.packageStatus === 'aligned') return t('agents.detail.system.packageLocked')
  if (props.packageStatus === 'aligned') return t('agents.detail.system.packageAligned')
  if (props.packageStatus === 'pending') return t('agents.detail.system.packagePending')
  return props.packageStatus || '—'
})

const platform = computed(() => agentPlatform(props.agent))
const linuxNode = computed(() => agentOperatingSystem(props.agent) === 'linux')
const signatures = computed(() => {
  const rows = []
  const desired = props.agent.desired_package_sha256?.trim()
  if (props.runningSha) rows.push({ label: t('agents.detail.system.runningSha'), value: props.runningSha })
  if (desired && desired.toLowerCase() !== props.runningSha.toLowerCase()) {
    rows.push({ label: t('agents.detail.system.desiredSha'), value: desired })
  }
  return rows
})

const isWindowsNode = computed(() => agentOperatingSystem(props.agent) === 'windows')

function formatDateTime(value) {
  const date = new Date(value)
  return value && Number.isFinite(date.getTime()) ? date.toLocaleString(locale.value) : '—'
}

// ---- Runtime logs (fetched on demand through the task channel) ----
const level = ref('')
const keyword = ref('')
const loadedKeyword = ref('')
const entries = ref([])
const loading = ref(false)
const loaded = ref(false)
const error = ref('')
const offline = ref('')

const hasUnappliedSearch = computed(() => loaded.value && loadedKeyword.value !== keyword.value.trim())
const fetchLabel = computed(() => {
  if (loading.value) return t('agents.detail.runtimeLogs.loading')
  if (error.value || offline.value) return t('common.retry')
  if (hasUnappliedSearch.value) return t('agents.detail.runtimeLogs.search')
  return t(loaded.value ? 'agents.detail.runtimeLogs.refresh' : 'agents.detail.runtimeLogs.fetch')
})
const levelOptions = computed(() => [
  { value: '', label: t('agents.detail.runtimeLogs.allLevels') },
  { value: 'error', label: 'ERROR' },
  { value: 'warn', label: 'WARN' },
  { value: 'info', label: 'INFO' },
  { value: 'debug', label: 'DEBUG' },
])

const nodeOffline = computed(() => !props.agent.is_local && getAgentStatus(props.agent) === 'offline')
const logsEnabled = ref(true)
const truncated = ref(false)
const runtimeLogsSubtitle = computed(() => t(
  truncated.value ? 'agents.detail.runtimeLogs.limited' : 'agents.detail.runtimeLogs.subtitleCount',
  { count: entries.value.length }
))

let request = 0
onBeforeUnmount(() => { request++ })
watch(() => props.agentId, () => {
  request++
  level.value = ''
  keyword.value = loadedKeyword.value = ''
  entries.value = []
  loading.value = loaded.value = false
  logsEnabled.value = true
  error.value = offline.value = ''
})

async function loadRuntimeLogs() {
  const id = props.agentId
  if (!id || loading.value || nodeOffline.value) return
  const run = ++request
  loading.value = true
  error.value = offline.value = ''
  try {
    const q = keyword.value.trim()
    const res = await fetchAgentRuntimeLogs(id, { level: level.value, q, limit: 200 })
    if (run !== request || props.agentId !== id) return
    logsEnabled.value = res.enabled !== false
    entries.value = logsEnabled.value && Array.isArray(res.entries) ? res.entries : []
    truncated.value = Boolean(res.truncated)
    loadedKeyword.value = q
    loaded.value = true
  } catch (err) {
    if (run !== request || props.agentId !== id) return
    entries.value = []
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      offline.value = err?.serverMessage || t('agents.detail.runtimeLogs.offlineFallback')
    } else {
      error.value = err?.serverMessage || err?.message || t('agents.detail.runtimeLogs.errorFallback')
    }
  } finally {
    if (run === request) loading.value = false
  }
}

function formatLogTime(raw) {
  if (!raw) return '—'
  const stamp = formatPanelDateTime(raw)
  return stamp.length === 19 ? stamp.slice(5) : stamp
}

function levelTone(value) {
  switch (String(value || '').toLowerCase()) {
    case 'error':
      return 'danger'
    case 'warn':
      return 'warning'
    case 'debug':
      return 'neutral'
    default:
      return 'primary'
  }
}
</script>

<style scoped>
.agent-system__prior { color: var(--color-text-secondary); font-size: var(--text-xs); }
.agent-system :deep(.node-revision) { max-width: 35rem; }
.agent-system {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-6);
  min-width: 0;
  container-type: inline-size;
}

.agent-system :deep(.section-block__header) { align-items: center; }
.agent-system__sync :deep(.section-block__body:empty) { display: none; }
.agent-system__time,
.runtime-logs__count { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-system__status { color: var(--color-text-secondary); font-size: var(--text-sm); font-weight: var(--font-medium); }
.agent-system .is-danger { color: var(--color-danger-text); }
.agent-system .is-info { color: var(--color-info-text); }
.agent-system .is-warning { color: var(--color-warning-text); }

.agent-system__message {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.65;
  max-height: 12rem;
  overflow-y: auto;
  overflow-wrap: break-word;
  word-break: normal;
  white-space: pre-wrap;
}

.agent-system__groups {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-5) var(--space-10);
}

.agent-system__group { display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: var(--space-2); min-width: 0; }
.agent-system__identity-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-1);
}
.agent-system__identity-title button { color: var(--color-primary); }
.agent-system__group-title { display: flex; align-items: center; min-height: 2.125rem; margin: 0; color: var(--color-text-primary); font-size: var(--text-sm); font-weight: var(--font-semibold); }
.agent-system__kv { display: grid; grid-template-columns: minmax(0, 1fr); margin: 0; gap: var(--space-1); }
.agent-system__kv-row {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  align-items: center;
  gap: var(--space-3);
  min-height: 1.75rem;
  min-width: 0;
  font-size: var(--text-sm);
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-system__kv-row dt { min-width: 0; color: var(--color-text-tertiary); }
.agent-system__kv-row dd { min-width: 0; margin: 0; color: var(--color-text-primary); text-align: right; }
.agent-system__mono { min-width: 0; color: inherit; font-family: var(--font-mono); font-size: var(--text-xs); }
.agent-system__copy { display: flex; align-items: center; justify-content: flex-end; gap: var(--space-1); }

.agent-system__more > summary {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: fit-content;
  max-width: 100%;
  min-height: 2rem;
  cursor: pointer;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  list-style: none;
  overflow-wrap: break-word;
  word-break: normal;
}
.agent-system__more > summary::-webkit-details-marker { display: none; }
.agent-system__more[open] > summary span { transform: rotate(180deg); }
.agent-system__more .agent-system__kv { margin-top: var(--space-2); gap: var(--space-2); }

.runtime-logs {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
}
.runtime-logs__toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.runtime-logs__select { width: 8rem; max-width: 100%; }
.runtime-logs__search { flex: 1 1 12rem; min-width: 0; width: auto; }
.runtime-logs__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  max-height: 24rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-y: auto;
}
.runtime-logs__row {
  display: grid;
  grid-template-columns: auto 3.25rem minmax(0, 1fr);
  padding: var(--space-2-5) var(--space-3);
  align-items: start;
  gap: var(--space-1) var(--space-2);
  line-height: 1.55;
  overflow-wrap: break-word;
  word-break: normal;
}
.runtime-logs__row + .runtime-logs__row { border-top: 1px solid var(--color-border-subtle); }
.runtime-logs__time { color: var(--color-text-secondary); }
.runtime-logs__level { font-weight: var(--font-semibold); }
.runtime-logs__level.is-primary { color: var(--color-info-text); }
.runtime-logs__level.is-neutral { color: var(--color-text-muted); }
.runtime-logs__count > span { margin-left: var(--space-2); }
.runtime-logs__msg { color: var(--color-text-primary); white-space: pre-wrap; }
.runtime-logs__count,
.runtime-logs__empty { margin: 0; }
.runtime-logs__empty { color: var(--color-text-secondary); font-size: var(--text-sm); }

@container (max-width: 42rem) {
  .agent-system__groups { grid-template-columns: minmax(0, 1fr); }
  .agent-system__more .agent-system__kv-row { grid-template-columns: minmax(0, 1fr) minmax(0, 40%); }
  .agent-system__more .agent-system__kv-row:has(code) { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
  .agent-system__more .agent-system__copy { justify-content: space-between; text-align: left; }
}
@container (max-width: 32rem) {
  .runtime-logs__search { flex-basis: 100%; order: -1; }
  .runtime-logs__select { flex: 1 1 6.5rem; width: auto; }
  .runtime-logs__row { grid-template-columns: auto minmax(0, 1fr); }
  .runtime-logs__msg { grid-column: 1 / -1; }
}
</style>
