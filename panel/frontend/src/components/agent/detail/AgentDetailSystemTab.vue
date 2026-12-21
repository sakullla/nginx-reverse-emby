<template>
  <div class="agent-system" data-testid="detail-tab-system">
    <SectionCard :title="t('agents.detail.sections.systemInfo')" heading-tag="h2" data-testid="detail-system-info">
      <div class="agent-system__groups">
        <section class="agent-system__group" data-testid="detail-system-package">
          <h3 class="agent-system__group-title">{{ t('agents.detail.system.packageTitle') }}</h3>
          <dl class="agent-system__kv">
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.version') }}</dt><dd>{{ version }}</dd></div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.platform') }}</dt><dd>{{ agent.runtime_package_platform || agent.platform || '—' }}</dd></div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.arch') }}</dt><dd>{{ agent.runtime_package_arch || '—' }}</dd></div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.runningSha') }}</dt><dd class="agent-system__mono" :title="runningSha">{{ shortSha(runningSha) }}</dd></div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.desiredSha') }}</dt><dd class="agent-system__mono" :title="agent.desired_package_sha256 || ''">{{ shortSha(agent.desired_package_sha256) }}</dd></div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.packageStatus') }}</dt><dd>{{ packageStatusLabel }}</dd></div>
          </dl>
        </section>

        <section class="agent-system__group" data-testid="detail-system-identity">
          <h3 class="agent-system__group-title">{{ t('agents.detail.system.identityTitle') }}</h3>
          <dl class="agent-system__kv">
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.role') }}</dt><dd>{{ agentModeLabel(agent.mode, t) }}</dd></div>
            <div class="agent-system__kv-row" data-testid="detail-identity-ipv4">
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
            <div class="agent-system__kv-row" data-testid="detail-identity-ipv6">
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
            <div class="agent-system__kv-row" data-testid="detail-identity-domain"><dt>{{ t('agents.detail.system.domain') }}</dt><dd>{{ agent.ddns_domain || '—' }}</dd></div>
            <div class="agent-system__kv-row" data-testid="detail-identity-ddns-status">
              <dt>{{ t('agents.detail.system.ddnsStatus') }}</dt>
              <dd><BaseBadge :tone="ddnsBadge.tone" size="sm">{{ ddnsBadge.label }}</BaseBadge></dd>
            </div>
            <div class="agent-system__kv-row"><dt>{{ t('agents.detail.system.lastSeen') }}</dt><dd>{{ formatDateTime(agent.last_seen_at) }}</dd></div>
          </dl>
        </section>
      </div>
    </SectionCard>

    <SectionCard :title="t('agents.detail.capabilities.title')" heading-tag="h2" data-testid="detail-system-capabilities">
      <BaseCallout
        v-if="isWindowsNode"
        tone="warning"
        compact
        :title="t('agents.detail.capabilities.windowsSandboxTitle')"
        class="agent-system__cap-callout"
        data-testid="detail-windows-sandbox-notice"
      >
        {{ t('agents.detail.capabilities.windowsSandboxDesc') }}
      </BaseCallout>
      <dl class="agent-system__kv agent-system__kv--single">
        <div class="agent-system__kv-row">
          <dt>{{ t('agents.detail.capabilities.coreForwarding') }}</dt>
          <dd><BaseBadge tone="success" size="sm">{{ t('agents.detail.capabilities.supported') }}</BaseBadge></dd>
        </div>
        <div class="agent-system__kv-row">
          <dt>{{ t('agents.detail.capabilities.wasmPolicy') }}</dt>
          <dd><BaseBadge tone="success" size="sm">{{ t('agents.detail.capabilities.supported') }}</BaseBadge></dd>
        </div>
        <div class="agent-system__kv-row">
          <dt>{{ t('agents.detail.capabilities.processPlugin') }}</dt>
          <dd>
            <BaseBadge :tone="isWindowsNode ? 'warning' : 'success'" size="sm">
              {{ isWindowsNode ? t('agents.detail.capabilities.linuxOnly') : t('agents.detail.capabilities.supported') }}
            </BaseBadge>
          </dd>
        </div>
      </dl>
    </SectionCard>

    <SectionCard :title="t('agents.detail.sections.syncEvents')" heading-tag="h2" data-testid="detail-sync-events">
      <template #actions>
        <BaseBadge :tone="syncTone" size="sm">{{ syncLabel }}</BaseBadge>
      </template>
      <dl class="agent-system__kv agent-system__kv--single">
        <div class="agent-system__kv-row">
          <dt>{{ t('agents.detail.sync.status') }}</dt>
          <dd><BaseBadge :tone="syncTone" size="sm">{{ syncLabel }}</BaseBadge></dd>
        </div>
        <div class="agent-system__kv-row"><dt>{{ t('agents.detail.sync.message') }}</dt><dd class="agent-system__wrap">{{ agent.last_apply_message || '—' }}</dd></div>
        <div class="agent-system__kv-row"><dt>{{ t('agents.detail.sync.time') }}</dt><dd>{{ formatDateTime(agent.last_apply_at) }}</dd></div>
      </dl>
    </SectionCard>

    <SectionCard
      :title="t('agents.detail.sections.runtimeLogs')"
      :description="runtimeLogsSubtitle"
      heading-tag="h2"
      data-testid="detail-runtime-logs-section"
    >
      <div class="runtime-logs" data-testid="detail-runtime-logs-panel">
        <form class="runtime-logs__toolbar" @submit.prevent="loadRuntimeLogs">
          <BaseSelect
            v-model="level"
            class="runtime-logs__select"
            :options="levelOptions"
            :aria-label="t('agents.detail.runtimeLogs.levelAria')"
            data-testid="detail-runtime-logs-level"
            @update:model-value="loadRuntimeLogs"
          />
          <input
            v-model.trim="keyword"
            type="search"
            class="input-base runtime-logs__search"
            :aria-label="t('agents.detail.runtimeLogs.searchPlaceholder')"
            :placeholder="t('agents.detail.runtimeLogs.searchPlaceholder')"
            data-testid="detail-runtime-logs-search"
          />
          <BaseButton
            type="submit"
            variant="secondary"
            :disabled="loading"
            data-testid="detail-runtime-logs-refresh"
          >
            {{ loading ? t('agents.detail.runtimeLogs.loading') : (loaded ? t('agents.detail.runtimeLogs.refresh') : t('agents.detail.runtimeLogs.fetch')) }}
          </BaseButton>
        </form>

        <BaseCallout v-if="offline" tone="warning" compact data-testid="detail-runtime-logs-offline">{{ offline }}</BaseCallout>
        <BaseCallout v-else-if="error" tone="danger" compact data-testid="detail-runtime-logs-error">{{ error }}</BaseCallout>
        <div v-else-if="entries.length" class="runtime-logs__list" data-testid="detail-runtime-logs-list">
          <div v-for="(entry, idx) in entries" :key="`${entry.timestamp}-${idx}`" class="runtime-logs__row">
            <span class="runtime-logs__time">{{ formatLogTime(entry.timestamp) }}</span>
            <BaseBadge :tone="levelTone(entry.level)" size="sm">{{ (entry.level || 'info').toUpperCase() }}</BaseBadge>
            <span class="runtime-logs__msg">{{ entry.message }}</span>
          </div>
        </div>
        <p v-else class="runtime-logs__empty">
          {{ loaded ? t('agents.detail.runtimeLogs.emptyLoaded') : t('agents.detail.runtimeLogs.emptyIdle') }}
        </p>
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import { fetchAgentRuntimeLogs } from '../../../api/logs'
import { getAgentStatus } from '../../../utils/agentHelpers.js'
import BaseBadge from '../../base/BaseBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import BaseCallout from '../../base/BaseCallout.vue'
import BaseSelect from '../../base/BaseSelect.vue'
import SectionCard from '../../base/SectionCard.vue'
import CopyButton from '../../common/CopyButton.vue'
import { agentModeLabel } from '../agentEdit.js'
import { shortSha } from './agentDetailFormat.js'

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

const { t, locale } = useI18n()

const packageStatusLabel = computed(() => {
  if (props.packageStatus === 'aligned') return t('agents.detail.system.packageAligned')
  if (props.packageStatus === 'pending') return t('agents.detail.system.packagePending')
  return '—'
})

const isWindowsNode = computed(() => {
  const raw = String(props.agent?.platform || props.agent?.runtime_package_platform || '').trim().toLowerCase()
  return raw.startsWith('windows')
})

function formatDateTime(value) {
  return value ? new Date(value).toLocaleString(locale.value) : '—'
}

// ---- Runtime logs (fetched on demand through the task channel) ----
const level = ref('')
const keyword = ref('')
const entries = ref([])
const loading = ref(false)
const loaded = ref(false)
const error = ref('')
const offline = ref('')

const levelOptions = computed(() => [
  { value: '', label: t('agents.detail.runtimeLogs.allLevels') },
  { value: 'error', label: 'ERROR' },
  { value: 'warn', label: 'WARN' },
  { value: 'info', label: 'INFO' },
  { value: 'debug', label: 'DEBUG' },
])

const runtimeLogsSubtitle = computed(() => {
  if (offline.value) return t('agents.detail.runtimeLogs.subtitleOffline')
  if (!loaded.value) return t('agents.detail.runtimeLogs.subtitleIdle')
  return t('agents.detail.runtimeLogs.subtitleCount', { count: entries.value.length })
})

watch(() => props.agentId, () => {
  entries.value = []
  loaded.value = false
  error.value = ''
  offline.value = ''
})

async function loadRuntimeLogs() {
  if (!props.agentId) return
  loading.value = true
  error.value = ''
  offline.value = ''
  if (props.agent && !props.agent.is_local && getAgentStatus(props.agent) !== 'online') {
    entries.value = []
    loaded.value = true
    offline.value = t('agents.detail.runtimeLogs.offlineNotice')
    loading.value = false
    return
  }
  try {
    const res = await fetchAgentRuntimeLogs(props.agentId, { level: level.value, q: keyword.value, limit: 200 })
    entries.value = res.entries || []
    loaded.value = true
  } catch (err) {
    entries.value = []
    loaded.value = true
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      offline.value = err?.serverMessage || t('agents.detail.runtimeLogs.offlineFallback')
    } else {
      error.value = err?.serverMessage || err?.message || t('agents.detail.runtimeLogs.errorFallback')
    }
  } finally {
    loading.value = false
  }
}

function formatLogTime(raw) {
  if (!raw) return '—'
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? String(raw) : d.toLocaleTimeString(locale.value)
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
.agent-system {
  display: grid;
  gap: var(--space-4);
}

.agent-system__cap-callout {
  margin-bottom: var(--space-3);
}

.agent-system__groups {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-5);
}

.agent-system__group {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  min-width: 0;
}

.agent-system__group-title {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.agent-system__kv {
  display: grid;
  margin: 0;
}

.agent-system__kv-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-height: 2.25rem;
  padding: var(--space-1-5) 0;
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
}

.agent-system__kv-row:last-child {
  border-bottom: 0;
}

.agent-system__kv-row dt {
  flex-shrink: 0;
  color: var(--color-text-secondary);
}

.agent-system__kv-row dd {
  min-width: 0;
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  text-align: right;
  overflow-wrap: anywhere;
}

.agent-system__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.agent-system__copy {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-1);
}

.agent-system__wrap {
  white-space: pre-wrap;
}

.runtime-logs {
  display: grid;
  gap: var(--space-3);
}

.runtime-logs__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.runtime-logs__select {
  width: auto;
  min-width: 8rem;
}

.runtime-logs__search {
  flex: 1 1 12rem;
  width: auto;
}

.runtime-logs__list {
  display: grid;
  gap: var(--space-1);
  max-height: 24rem;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-y: auto;
}

.runtime-logs__row {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  line-height: 1.5;
  word-break: break-word;
}

.runtime-logs__time {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.runtime-logs__msg {
  flex: 1;
  color: var(--color-text-primary);
}

.runtime-logs__empty {
  margin: 0;
  padding: var(--space-6) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
}

@media (max-width: 1023px) {
  .agent-system__cap-callout {
  margin-bottom: var(--space-3);
}

.agent-system__groups {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
