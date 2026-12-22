<template>
  <article
    class="mcp-client"
    :class="{ 'mcp-client--inactive': isInactive }"
    :data-testid="'mcp-client-card-' + client.id"
  >
    <div class="mcp-client__header">
      <div class="mcp-client__identity">
        <div class="mcp-client__title-row">
          <strong class="mcp-client__name">{{ client.name }}</strong>
          <BaseBadge :tone="statusTone" dot>{{ statusLabel }}</BaseBadge>
        </div>
        <div class="mcp-client__id-row">
          <CopyField :value="client.id" inline />
        </div>
      </div>

      <div class="mcp-client__actions">
        <BaseButton
          size="sm"
          variant="secondary"
          :disabled="busy"
          data-testid="mcp-client-audit"
          @click="$emit('audit', client.id)"
        >
          {{ t('mcpCenter.clients.auditBtn') }}
        </BaseButton>
        <template v-if="!isInactive">
          <BaseButton
            size="sm"
            variant="secondary"
            :disabled="busy"
            data-testid="mcp-restrict"
            @click="$emit('restrict', client)"
          >
            {{ t('mcpCenter.clients.restrictBtn') }}
          </BaseButton>
          <BaseButton
            size="sm"
            variant="secondary"
            :disabled="busy || !secure"
            data-testid="mcp-rotate"
            @click="$emit('rotate', client)"
          >
            {{ t('mcpCenter.clients.rotateBtn') }}
          </BaseButton>
          <BaseButton
            size="sm"
            variant="danger-soft"
            :disabled="busy"
            data-testid="mcp-revoke"
            @click="$emit('revoke', client)"
          >
            {{ t('mcpCenter.clients.revokeBtn') }}
          </BaseButton>
        </template>
      </div>
    </div>

    <div class="mcp-client__effective">
      <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.effectiveActions') }}</span>
      <div class="mcp-client__badges">
        <BaseBadge
          v-for="action in effectiveActions"
          :key="action"
          :tone="actionTone(action)"
          size="sm"
        >
          {{ t(`mcpCenter.actions.${action}`) }}
        </BaseBadge>
        <span v-if="!effectiveActions.length" class="mcp-client__muted">{{ t('mcpCenter.clients.noEffectiveActions') }}</span>
      </div>
    </div>

    <div class="mcp-client__meta-grid">
      <div class="mcp-client__meta-item">
        <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.lastUsed') }}</span>
        <span class="mcp-client__meta-value">{{ client.last_used_at ? formatDate(client.last_used_at) : t('mcpCenter.clients.neverUsed') }}</span>
      </div>
      <div class="mcp-client__meta-item">
        <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.expires') }}</span>
        <span class="mcp-client__meta-value mcp-client__expiry">
          <span>{{ client.expires_at ? formatDate(client.expires_at) : t('mcpCenter.clients.neverExpires') }}</span>
          <BaseBadge v-if="expiryHint" :tone="expiryTone" size="sm">{{ expiryHint }}</BaseBadge>
        </span>
      </div>
      <div class="mcp-client__meta-item">
        <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.scopeSummary') }}</span>
        <div class="mcp-client__badges">
          <BaseBadge v-for="pill in scopeSummaryPills" :key="pill" tone="neutral" size="sm">{{ pill }}</BaseBadge>
          <span v-if="!scopeSummaryPills.length" class="mcp-client__muted">—</span>
        </div>
      </div>
    </div>

    <div class="mcp-client__scope-toggle">
      <BaseButton
        size="sm"
        variant="ghost"
        :aria-expanded="expanded ? 'true' : 'false'"
        @click="expanded = !expanded"
      >
        {{ expanded ? t('mcpCenter.clients.toggleScopeHide') : t('mcpCenter.clients.toggleScopeShow') }}
      </BaseButton>
    </div>

    <div v-if="expanded" class="mcp-client__scope-detail">
      <div class="mcp-client__detail-row">
        <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.issuer') }}</span>
        <code class="mcp-client__mono">{{ client.issuer_id || '—' }}</code>
      </div>
      <div class="mcp-client__detail-row">
        <span class="mcp-client__meta-label">{{ t('mcpCenter.clients.quotas') }}</span>
        <span>{{ t('mcpCenter.clients.rpmUnit', { count: client.requests_per_minute || 60 }) }} · {{ t('mcpCenter.clients.diagUnit', { count: client.max_diagnostics || 2 }) }}</span>
      </div>
      <div v-for="key in SCOPE_KEYS" :key="key" class="mcp-client__detail-row">
        <span class="mcp-client__meta-label">{{ t(`mcpCenter.scope.${key}.label`) }}</span>
        <code class="mcp-client__mono">{{ formatScopeValues(client[key]) }}</code>
      </div>
    </div>
  </article>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseBadge, BaseButton, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { NON_WRITE_ACTIONS, READ_ONLY_ACTIONS, SCOPE_KEYS } from '../settings/mcpModel'

const props = defineProps({
  client: { type: Object, required: true },
  globalEnabled: { type: Boolean, default: false },
  secure: { type: Boolean, default: true },
  busy: { type: Boolean, default: false }
})

defineEmits(['audit', 'restrict', 'rotate', 'revoke'])

const { t, locale } = useI18n()
const expanded = ref(false)

const isExpired = computed(() => Boolean(props.client.expires_at && new Date(props.client.expires_at) <= new Date()))
const isInactive = computed(() => Boolean(props.client.revoked_at || isExpired.value))

const statusKey = computed(() => {
  if (props.client.revoked_at) return 'revoked'
  if (isExpired.value) return 'expired'
  return props.globalEnabled ? 'enabled' : 'paused'
})

const statusLabel = computed(() => t(`mcpCenter.clients.states.${statusKey.value}`))

const statusTone = computed(() => {
  switch (statusKey.value) {
    case 'enabled': return 'success'
    case 'paused': return 'warning'
    case 'revoked': return 'danger'
    default: return 'neutral'
  }
})

const effectiveActions = computed(() => {
  if (!props.globalEnabled || isInactive.value) return []
  return Array.isArray(props.client.effective_actions) ? props.client.effective_actions : []
})

function actionTone(action) {
  if (!NON_WRITE_ACTIONS.has(action)) return 'danger'
  if (!READ_ONLY_ACTIONS.has(action)) return 'warning'
  return 'primary'
}

function formatDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
}

const expiryMeta = computed(() => {
  if (!props.client.expires_at || isInactive.value) return null
  const diffMs = new Date(props.client.expires_at).getTime() - Date.now()
  if (diffMs <= 0) return null
  const hours = Math.ceil(diffMs / 3600000)
  if (hours <= 6) return { label: t('mcpCenter.clients.expiresSoon'), tone: 'danger' }
  if (hours < 48) return { label: t('mcpCenter.clients.expiresInHours', { hours }), tone: 'warning' }
  const days = Math.ceil(diffMs / 86400000)
  return { label: t('mcpCenter.clients.expiresInDays', { days }), tone: days <= 7 ? 'warning' : 'neutral' }
})

const expiryHint = computed(() => expiryMeta.value?.label || '')
const expiryTone = computed(() => expiryMeta.value?.tone || 'neutral')

const scopeSummaryPills = computed(() => {
  const pills = []
  const c = props.client
  if (c.service_ids?.length) pills.push(t('mcpCenter.clients.servicesCount', { count: c.service_ids.length }))
  if (c.resource_groups?.length) pills.push(t('mcpCenter.clients.groupsCount', { count: c.resource_groups.length }))
  if (c.agent_ids?.length) pills.push(t('mcpCenter.clients.nodesCount', { count: c.agent_ids.length }))
  if (c.domains?.length) pills.push(t('mcpCenter.clients.domainsCount', { count: c.domains.length }))
  if (c.ports?.length) pills.push(t('mcpCenter.clients.portsCount', { count: c.ports.length }))
  if (c.destinations?.length) pills.push(t('mcpCenter.clients.destinationsCount', { count: c.destinations.length }))
  return pills
})

function formatScopeValues(values) {
  if (!Array.isArray(values) || !values.length) return '—'
  return values.join(', ')
}
</script>

<style scoped>
.mcp-client {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-client--inactive {
  opacity: 0.78;
}

.mcp-client__header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.mcp-client__identity {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.mcp-client__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-client__name {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.mcp-client__id-row {
  display: flex;
  align-items: center;
  min-width: 0;
}

.mcp-client__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.mcp-client__effective {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-client__badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-client__meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
  gap: var(--space-3);
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-client__meta-item {
  display: grid;
  align-content: start;
  gap: var(--space-1);
  min-width: 0;
}

.mcp-client__meta-label {
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.mcp-client__meta-value {
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.mcp-client__expiry {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.mcp-client__muted {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.mcp-client__scope-toggle {
  display: flex;
  justify-content: flex-start;
  margin-top: calc(var(--space-1) * -1);
}

.mcp-client__scope-detail {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  min-width: 0;
}

.mcp-client__detail-row {
  display: grid;
  grid-template-columns: minmax(7rem, 9rem) minmax(0, 1fr);
  gap: var(--space-2);
  align-items: baseline;
  min-width: 0;
}

.mcp-client__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

@media (max-width: 640px) {
  .mcp-client__detail-row {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
}
</style>
