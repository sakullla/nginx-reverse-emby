<template>
  <article class="mcp-client" :data-testid="'mcp-client-card-' + client.id">
    <div class="client-summary">
      <div class="client-identity">
        <button
          type="button"
          class="client-name"
          :aria-expanded="expanded"
          :aria-controls="expanded ? detailId : undefined"
          data-testid="mcp-client-details"
          @click="expanded = !expanded"
        >
          <bdi>{{ client.name || client.id }}</bdi>
          <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
        </button>
        <span class="client-state" :data-state="status">{{ t('mcpCenter.clients.states.' + status) }}</span>
      </div>
      <div class="client-meta">
        <span v-if="!inactive" :class="{ warning: canWrite }">{{ permissions }}</span>
        <span v-if="!inactive">{{ scopeSummary }}</span>
        <span v-if="!inactive" :class="{ warning: expiring }">{{ expiryHint }}</span>
        <span v-if="inactive">{{ t('mcpCenter.clients.lastUsed') }} · {{ lastUsed }}</span>
      </div>
    </div>
    <div class="client-actions">
      <BaseButton
        size="sm"
        variant="ghost"
        :aria-label="t('mcpCenter.clients.auditBtn') + ' · ' + client.name"
        data-testid="mcp-client-audit"
        @click="$emit('audit', client.id)"
      >
        {{ t('mcpCenter.clients.auditBtn') }}
      </BaseButton>
      <BaseButton
        v-if="!inactive && client.resource_scope"
        size="sm"
        variant="ghost"
        :disabled="busy"
        :aria-label="t('mcpCenter.clients.restrictBtn') + ' · ' + client.name"
        data-testid="mcp-restrict"
        @click="$emit('restrict', client)"
      >
        {{ t('mcpCenter.clients.restrictBtn') }}
      </BaseButton>
      <BaseActionMenu
        v-if="!inactive"
        :items="moreActions"
        :label="t('common.moreActions') + ' · ' + client.name"
        data-testid="mcp-client-menu"
        @select="$emit($event.id, client)"
      />
    </div>
    <dl v-if="expanded" :id="detailId" class="client-details">
      <div>
        <dt>{{ t('mcpCenter.clients.id') }}</dt>
        <dd><CopyField :value="client.id" :label="t('mcpCenter.clients.id')" inline /></dd>
      </div>
      <div>
        <dt>{{ t('mcpCenter.clients.effectiveActions') }}</dt>
        <dd>{{ actionList || t('mcpCenter.clients.noEffectiveActions') }}</dd>
      </div>
      <div v-if="!inactive">
        <dt>{{ t('mcpCenter.clients.lastUsed') }}</dt>
        <dd>{{ lastUsed }}</dd>
      </div>
      <div>
        <dt>{{ t('mcpCenter.clients.expires') }}</dt>
        <dd>{{ client.expires_at ? formatDate(client.expires_at) : t('mcpCenter.clients.neverExpires') }}</dd>
      </div>
      <div v-if="client.issuer_id">
        <dt>{{ t('mcpCenter.clients.issuer') }}</dt>
        <dd>{{ client.issuer_id }}</dd>
      </div>
      <div>
        <dt>{{ t('mcpCenter.clients.quotas') }}</dt>
        <dd>
          {{ t('mcpCenter.clients.rpmUnit', { count: client.requests_per_minute || 60 }) }} ·
          {{ t('mcpCenter.clients.diagUnit', { count: client.max_diagnostics || 2 }) }}
        </dd>
      </div>
      <div v-if="client.resource_scope === 'all'">
        <dt>{{ t('mcpCenter.clients.scopeSummary') }}</dt>
        <dd>{{ t('mcpCenter.grant.all') }}</dd>
      </div>
      <div v-for="key in restrictedScopes" :key="key" class="client-scope">
        <dt>{{ t('mcpCenter.scope.' + key + '.label') }}</dt>
        <dd>{{ client[key].join(', ') }}</dd>
      </div>
    </dl>
  </article>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { BaseActionMenu, BaseButton, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { ACTION_KEYS, NON_WRITE_ACTIONS, READ_ONLY_ACTIONS, SCOPE_KEYS } from '../settings/mcpModel'

const props = defineProps({
  client: { type: Object, required: true },
  globalEnabled: Boolean,
  secure: Boolean,
  busy: Boolean,
  now: { type: Number, required: true }
})
defineEmits(['audit', 'restrict', 'rotate', 'revoke'])

const { t, locale } = useI18n()
const detailId = useId()
const expanded = ref(false)
const expiresAt = computed(() => Date.parse(props.client.expires_at))
const status = computed(() => {
  if (props.client.revoked_at) return 'revoked'
  if (expiresAt.value <= props.now) return 'expired'
  return props.globalEnabled ? 'enabled' : 'paused'
})
const inactive = computed(() => status.value === 'revoked' || status.value === 'expired')
const effectiveActions = computed(() => {
  if (status.value !== 'enabled') return []
  return Array.isArray(props.client.effective_actions) ? props.client.effective_actions : []
})
const canWrite = computed(() => effectiveActions.value.some(key => !NON_WRITE_ACTIONS.has(key)))
const permissions = computed(() => {
  const actions = effectiveActions.value
  if (!actions.length) return t('mcpCenter.clients.noEffectiveActions')
  if (ACTION_KEYS.every(key => actions.includes(key))) return t('mcpCenter.grant.full')
  if (canWrite.value) return t('mcpCenter.clients.writeAccess')
  if (actions.every(key => READ_ONLY_ACTIONS.has(key))) return t('mcpCenter.grant.readonly')
  return t('mcpCenter.clients.diagnosticAccess')
})

const actionList = computed(() => effectiveActions.value.map(key =>
  ACTION_KEYS.includes(key) ? t('mcpCenter.actions.' + key) : key
).join(locale.value === 'zh-CN' ? '、' : ', '))

const restrictedScopes = computed(() => SCOPE_KEYS.filter(key => Array.isArray(props.client[key]) && props.client[key].length))
const scopeSummary = computed(() => {
  const client = props.client
  const parts = []
  if (client.resource_scope === 'all') parts.push(t('mcpCenter.grant.all'))
  if (client.service_ids?.length) parts.push(t('mcpCenter.clients.servicesCount', { count: client.service_ids.length }))
  if (client.agent_ids?.length) parts.push(t('mcpCenter.clients.nodesCount', { count: client.agent_ids.length }))
  return parts.join(' · ') || t('mcpCenter.grant.reissue')
})

const moreActions = computed(() => [
  { id: 'rotate', label: t('mcpCenter.clients.rotateBtn'), disabled: props.busy || !props.secure || !props.client.resource_scope },
  { id: 'revoke', label: t('mcpCenter.clients.revokeBtn'), tone: 'danger', disabled: props.busy }
])

const lastUsed = computed(() => props.client.last_used_at ? formatDate(props.client.last_used_at) : t('mcpCenter.clients.neverUsed'))
const remaining = computed(() => expiresAt.value - props.now)
const expiring = computed(() => remaining.value <= 7 * 86400000)
const expiryHint = computed(() => {
  if (!props.client.expires_at) return t('mcpCenter.clients.neverExpires')
  if (!Number.isFinite(remaining.value)) return '—'
  const hours = Math.ceil(remaining.value / 3600000)
  if (hours <= 6) return t('mcpCenter.clients.expiresSoon')
  if (hours < 48) return t('mcpCenter.clients.expiresInHours', { hours })
  return t('mcpCenter.clients.expiresInDays', { days: Math.ceil(hours / 24) })
})

function formatDate(value) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale.value)
}
</script>

<style scoped>
.mcp-client {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2) var(--space-3);
  padding-block: var(--space-4);
  overflow-wrap: anywhere;
}

.mcp-client + .mcp-client { border-top: 1px solid var(--color-border-subtle); }
.mcp-client:last-child { padding-bottom: 0; }
.client-identity,
.client-meta,
.client-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}

.client-name {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  max-width: 100%;
  padding: 0;
  border: none;
  background: none;
  color: var(--color-text-primary);
  font: inherit;
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
  overflow-wrap: anywhere;
  text-align: start;
  cursor: pointer;
}

.client-name:hover { color: var(--color-primary); }
.client-name span,
.client-state,
.client-meta,
dt {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.client-name span { flex: none; }
.client-state::before {
  display: inline-block;
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  vertical-align: 0.14em;
  margin-inline-end: var(--space-1-5);
  background: currentColor;
}

.client-state[data-state="enabled"]::before { background: var(--color-success); }
.warning { color: var(--color-warning-text); }
.client-meta { margin-top: var(--space-1); line-height: 1.65; }
.client-actions { gap: var(--space-1); }
.client-details {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: var(--space-2) 0;
  line-height: 1.6;
  font-size: var(--text-sm);
}

dd { margin: 0; }
.client-scope { grid-column: 1 / -1; }
.client-scope dd {
  max-height: 10rem;
  overflow: auto;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

@container mcp (max-width: 610px) {
  .mcp-client { grid-template-columns: minmax(0, 1fr); }
  .client-actions { margin-inline-start: calc(-1 * var(--space-2)); }
  .client-actions > :last-child:not(.btn) { margin-inline-start: auto; }
}

@container mcp (max-width: 425px) {
  .client-details { grid-template-columns: minmax(0, 1fr); }
}
</style>
