<template>
  <article class="mcp-client" :data-testid="'mcp-client-card-' + client.id">
    <button
      type="button"
      class="client-summary"
      :aria-expanded="expanded"
      :aria-controls="expanded ? detailId : undefined"
      data-testid="mcp-client-details"
      @click="expanded = !expanded"
    >
      <span class="client-identity">
        <bdi>{{ client.name || client.id }}</bdi>
        <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </span>
      <span class="client-meta">
        <template v-if="inactive">
          <span>{{ t('mcpCenter.clients.states.' + status) }}</span>
          <span>{{ t('mcpCenter.clients.lastUsed') }} · {{ lastUsed }}</span>
        </template>
        <template v-else>
          <span :class="{ warning: canWrite }">{{ permissions }}</span>
          <span>{{ scopeSummary }}</span>
          <span :class="{ warning: expiring }">{{ expiryHint }}</span>
        </template>
      </span>
    </button>
    <BaseButton
      size="sm"
      variant="ghost"
      :aria-label="t('mcpCenter.clients.auditBtn') + ' · ' + client.name"
      data-testid="mcp-client-audit"
      @click="$emit('audit', client.id)"
    >
      {{ t('mcpCenter.clients.auditBtn') }}
    </BaseButton>
    <div v-if="expanded" :id="detailId" class="client-panel">
      <div v-if="!inactive" class="client-actions">
        <BaseButton v-if="client.resource_scope" size="sm" variant="ghost" :disabled="busy" data-testid="mcp-restrict" @click="$emit('restrict', client)">
          {{ t('mcpCenter.clients.restrictBtn') }}
        </BaseButton>
        <BaseButton v-if="client.resource_scope" size="sm" variant="ghost" :disabled="busy || !secure" data-testid="mcp-rotate" @click="$emit('rotate', client)">
          {{ t('mcpCenter.clients.rotateBtn') }}
        </BaseButton>
        <BaseButton size="sm" variant="ghost" class="revoke" :disabled="busy" data-testid="mcp-revoke" @click="$emit('revoke', client)">
          {{ t('mcpCenter.clients.revokeBtn') }}
        </BaseButton>
      </div>
      <dl class="client-details">
        <div class="client-key">
          <dt>{{ t('mcpCenter.clients.id') }}</dt>
          <dd><CopyField :value="client.id" :label="t('mcpCenter.clients.id')" inline /></dd>
        </div>
        <div class="client-permissions">
          <dt>{{ t('mcpCenter.clients.effectiveActions') }}</dt>
          <dd>{{ actionList || t('mcpCenter.clients.noEffectiveActions') }}</dd>
        </div>
        <div v-if="!inactive">
          <dt>{{ t('mcpCenter.clients.lastUsed') }}</dt>
          <dd :title="client.last_used_at">{{ lastUsed }}</dd>
        </div>
        <div>
          <dt>{{ t('mcpCenter.clients.expires') }}</dt>
          <dd :title="client.expires_at">{{ client.expires_at ? formatDate(client.expires_at) : t('mcpCenter.clients.neverExpires') }}</dd>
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
        <div v-if="inactive && client.resource_scope === 'all'">
          <dt>{{ t('mcpCenter.clients.scopeSummary') }}</dt>
          <dd>{{ t('mcpCenter.grant.all') }}</dd>
        </div>
        <div v-for="key in restrictedScopes" :key="key" class="client-scope">
          <dt>{{ t('mcpCenter.scope.' + key + '.label') }}</dt>
          <dd v-if="key === 'agent_ids'" :aria-busy="loadingNodes">
            <span v-if="loadingNodes">{{ t('mcpCenter.grant.loadingOptions') }}</span>
            <template v-else>
              <span v-for="node in nodes" :key="node.id" class="client-node">
                <bdi>{{ node.label }}</bdi>
                <CopyButton :value="node.id" :label="t('mcpCenter.scope.copyId', { name: node.label })" />
              </span>
            </template>
          </dd>
          <dd v-else>{{ client[key].join(', ') }}</dd>
        </div>
      </dl>
    </div>
  </article>
</template>

<script setup>
import { computed, ref, shallowRef, useId, watch } from 'vue'
import { fetchAgentOptions } from '../../api'
import { BaseButton, CopyField } from '../base'
import CopyButton from '../common/CopyButton.vue'
import { useI18n } from '../../i18n'
import { indexNodeNames } from './nodeNames'
import { ACTION_KEYS, OPS_ACTIONS, SERVICE_ACTIONS, NON_WRITE_ACTIONS, READ_ONLY_ACTIONS, SCOPE_KEYS, isInactiveClient } from '../settings/mcpModel'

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
  if (isInactiveClient(props.client, props.now)) return 'expired'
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
  if (!props.globalEnabled) return t('mcpCenter.clients.states.paused')
  if (!actions.length) return t('mcpCenter.clients.noEffectiveActions')
  if (actions.some(key => OPS_ACTIONS.includes(key))) return t('mcpCenter.grant.opsTitle')
  if (SERVICE_ACTIONS.every(key => actions.includes(key))) return t('mcpCenter.grant.full')
  if (canWrite.value) return t('mcpCenter.clients.writeAccess')
  if (actions.every(key => READ_ONLY_ACTIONS.has(key))) return t('mcpCenter.grant.readonly')
  return t('mcpCenter.clients.diagnosticAccess')
})

const actionList = computed(() => effectiveActions.value.map(key =>
  ACTION_KEYS.includes(key) ? t('mcpCenter.actions.' + key) : key
).join(locale.value === 'zh-CN' ? '、' : ', '))

const restrictedScopes = computed(() => SCOPE_KEYS.filter(key => Array.isArray(props.client[key]) && props.client[key].length))
const nodeIds = computed(() => expanded.value ? props.client.agent_ids || [] : [])
const loadingNodes = ref(false)
const nodeOptions = shallowRef([])
watch(nodeIds, async (ids, _, onCleanup) => {
  let cancelled = false
  onCleanup(() => { cancelled = true })
  nodeOptions.value = []
  loadingNodes.value = ids.length > 0
  const options = []
  // Bound both the query string and page size for large grants.
  for (let start = 0; start < ids.length; start += 50) {
    const batch = ids.slice(start, start + 50)
    try {
      const page = await fetchAgentOptions({ ids: batch, pageSize: batch.length })
      options.push(...page.items)
    } catch {
      // Keep other batches visible if some names cannot be resolved.
    }
    if (cancelled) return
  }
  nodeOptions.value = options
  loadingNodes.value = false
})
const nodes = computed(() => {
  const names = indexNodeNames(nodeOptions.value, t)
  return nodeIds.value.map(id => ({ id, label: names.get(id) || t('mcpCenter.scope.nodeUnavailable') }))
})
const scopeSummary = computed(() => {
  const client = props.client
  const parts = []
  if (client.resource_scope === 'all') parts.push(t('mcpCenter.grant.all'))
  if (client.service_ids?.length) parts.push(t('mcpCenter.clients.servicesCount', { count: client.service_ids.length }))
  if (client.agent_ids?.length) parts.push(t('mcpCenter.clients.nodesCount', { count: client.agent_ids.length }))
  return parts.join(' · ') || t('mcpCenter.grant.reissue')
})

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
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale.value, { dateStyle: 'short', timeStyle: 'short' })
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

.mcp-client:last-child { padding-bottom: 0; }
.client-summary {
  display: grid;
  gap: var(--space-1);
  padding: 0;
  border: none;
  background: none;
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.client-identity, .client-meta, .client-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-3);
}
.client-identity {
  flex-wrap: nowrap;
  gap: var(--space-2);
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
}
.client-summary:hover .client-identity { color: var(--color-primary); }
.client-identity span, .client-meta, dt {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.client-identity span { flex: none; }
.warning { color: var(--color-warning-text); }
.client-meta { line-height: 1.65; }
.client-panel { grid-column: 1 / -1; }
.client-actions { gap: var(--space-2); }
.client-actions .btn { padding-inline: var(--space-1); }
.client-actions .revoke { color: var(--color-danger-text); }
.client-details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: var(--space-2) 0;
  line-height: 1.6;
  font-size: var(--text-sm);
}

dd { margin: 0; }
.client-scope dd {
  max-height: 10rem;
  overflow: auto;
}
.client-node { display: inline-flex; align-items: center; gap: var(--space-1); max-width: 100%; margin-inline-end: var(--space-3); }

@container mcp (max-width: 425px) {
  .client-key, .client-permissions, .client-scope { grid-column: 1 / -1; }
  .mcp-client { column-gap: var(--space-1); }
  .mcp-client > .btn { padding-inline: var(--space-1); }
}
@container mcp (max-width: 306px) {
  .client-details { grid-template-columns: minmax(0, 1fr); }
}
</style>
