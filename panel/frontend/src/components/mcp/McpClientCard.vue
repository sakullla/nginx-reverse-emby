<template>
  <article class="mcp-client" :class="{ 'mcp-client--expired': canReplace }" :data-testid="'mcp-client-card-' + client.id">
    <button
      type="button"
      class="client-summary"
      :aria-expanded="expanded"
      :aria-controls="expanded ? detailId : undefined"
      data-testid="mcp-client-details"
      @click="expanded = !expanded"
    >
      <span class="client-icon" :class="{ 'client-icon--inactive': inactive }" aria-hidden="true">
        <span :class="inactive ? 'i-ph-keyhole' : canWrite ? 'i-ph-key-duotone' : 'i-ph-shield-check-duotone'"></span>
      </span>
      <span class="client-identity">
        <bdi>{{ client.name || client.id }}</bdi>
        <code v-if="showId && client.name">{{ client.id }}</code>
      </span>
      <span class="client-meta">
        <template v-if="inactive">
          <span>{{ t('mcpCenter.clients.states.' + status) }}</span>
          <span>{{ t('mcpCenter.clients.lastUsed') }} · {{ lastUsed }}</span>
        </template>
        <template v-else>
          <span :class="{ 'client-rights--write': canWrite }">{{ permissions }}</span>
          <span>{{ scopeSummary }}</span>
        </template>
      </span>
      <span v-if="!inactive" class="client-expiry" :class="{ warning: expiring }" :title="expiryTime">
        <span :class="client.expires_at ? 'i-ph-clock' : 'i-ph-infinity'" aria-hidden="true"></span>
        {{ expiryHint }}
      </span>
      <span class="client-chevron" aria-hidden="true">
        <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'"></span>
      </span>
    </button>
    <BaseButton
      v-if="canReplace"
      variant="secondary"
      size="sm"
      :disabled="busy"
      :aria-label="t('mcpCenter.clients.reissue') + ' · ' + (client.name || client.id)"
      data-testid="mcp-reissue"
      @click="$emit('reissue', client)"
    >{{ t('mcpCenter.clients.reissue') }}</BaseButton>
    <div v-if="expanded" :id="detailId" class="client-panel">
      <div class="client-actions">
        <BaseButton
          size="sm"
          variant="ghost"
          :aria-label="t('mcpCenter.clients.auditBtn') + ' · ' + client.name"
          data-testid="mcp-client-audit"
          @click="$emit('audit', client.id)"
        >
          <span class="i-ph-clock-counter-clockwise" aria-hidden="true"></span>
          {{ t('mcpCenter.clients.auditBtn') }}
        </BaseButton>
        <BaseButton v-if="!inactive && client.resource_scope" size="sm" variant="ghost" :disabled="busy" data-testid="mcp-restrict" @click="$emit('restrict', client)">
          <span class="i-ph-shield" aria-hidden="true"></span>
          {{ t('mcpCenter.clients.restrictBtn') }}
        </BaseButton>
        <BaseButton v-if="!inactive && client.resource_scope" size="sm" variant="ghost" :disabled="busy || !secure" data-testid="mcp-rotate" @click="$emit('rotate', client)">
          <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
          {{ t('mcpCenter.clients.rotateBtn') }}
        </BaseButton>
        <BaseButton v-if="!inactive" size="sm" variant="ghost" class="revoke" :disabled="busy" data-testid="mcp-revoke" @click="$emit('revoke', client)">
          <span class="i-ph-prohibit" aria-hidden="true"></span>
          {{ t('mcpCenter.clients.revokeBtn') }}
        </BaseButton>
      </div>
      <dl class="client-details">
        <div class="client-key">
          <dt>{{ t('mcpCenter.clients.id') }}</dt>
          <dd><CopyField :value="client.id" :label="t('mcpCenter.clients.id')" inline /></dd>
        </div>
        <div class="client-permissions">
          <dt>
            {{ t('mcpCenter.clients.effectiveActions') }}
            <button
              v-if="hasCatalog && effectiveActions.length"
              type="button"
              class="client-tools"
              data-testid="mcp-client-tools"
              @click="$emit('tools', client.id)"
            >
              {{ t('mcpCenter.catalog.viewClient') }}
              <span class="i-ph-arrow-right" aria-hidden="true"></span>
            </button>
          </dt>
          <dd v-if="actionList.length" class="client-action-list">
            <span v-for="action in actionList" :key="action">{{ action }}</span>
          </dd>
          <dd v-else>{{ t('mcpCenter.clients.noEffectiveActions') }}</dd>
        </div>
        <div v-if="!inactive">
          <dt>{{ t('mcpCenter.clients.lastUsed') }}</dt>
          <dd :title="client.last_used_at">{{ lastUsed }}</dd>
        </div>
        <div>
          <dt>{{ t('mcpCenter.clients.expires') }}</dt>
          <dd :title="client.expires_at">{{ expiryTime }}</dd>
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
          <dt>{{ t('mcpCenter.scope.' + key + '.label') }} · {{ client[key].length }}</dt>
          <dd v-if="key === 'agent_ids'" :aria-busy="loadingNodes">
            <span v-if="loadingNodes">{{ t('mcpCenter.grant.loadingOptions') }}</span>
            <template v-else>
              <span v-if="nodeError" class="client-node-error" role="status">
                {{ t('mcpCenter.hero.nodeError') }}
                <BaseButton size="sm" variant="ghost" data-testid="mcp-node-retry" @click="nodeRevision++">
                  {{ t('mcpCenter.hero.retryNodes') }}
                </BaseButton>
              </span>
              <span v-for="node in nodes" :key="node.id" class="client-node">
                <bdi>{{ node.label }}</bdi>
                <CopyButton :value="node.id" :label="t('mcpCenter.scope.copyId', { name: node.label })" />
              </span>
            </template>
          </dd>
          <dd v-else class="client-services">
            <a
              v-for="id in visibleServiceIds"
              :key="id"
              :href="'/services/' + encodeURIComponent(id)"
              target="_blank"
              rel="noopener noreferrer"
              :aria-label="t('mcpCenter.hero.openService', { id })"
              :title="t('mcpCenter.hero.openService', { id })"
            >
              #{{ id }} <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </a>
            <BaseButton
              v-if="client.service_ids.length > SCOPE_PREVIEW"
              size="sm"
              variant="ghost"
              :aria-expanded="showServices"
              data-testid="mcp-client-service-toggle"
              @click="showServices = !showServices"
            >
              {{ t(showServices ? 'mcpCenter.clients.toggleScopeHide' : 'mcpCenter.clients.toggleScopeShow') }}
            </BaseButton>
          </dd>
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
import { panelTimeZone, formatPanelDateTime } from '../../utils/panelDateTime'
import { indexNodeNames } from './nodeNames'
import { ACTION_KEYS, OPS_ACTIONS, SERVICE_ACTIONS, NON_WRITE_ACTIONS, READ_ONLY_ACTIONS, SCOPE_KEYS, activeClientActions, isExpiringClient, isInactiveClient } from '../settings/mcpModel'

const props = defineProps({
  client: { type: Object, required: true },
  showId: Boolean,
  hasCatalog: Boolean,
  globalEnabled: Boolean,
  canReissue: Boolean,
  secure: Boolean,
  busy: Boolean,
  now: { type: Number, required: true }
})
defineEmits(['tools', 'audit', 'restrict', 'rotate', 'revoke', 'reissue'])

const { t } = useI18n()
const detailId = useId()
const expanded = ref(false)
const expiresAt = computed(() => Date.parse(props.client.expires_at))
const status = computed(() => {
  if (props.client.revoked_at) return 'revoked'
  if (isInactiveClient(props.client, props.now)) return 'expired'
  return props.globalEnabled ? 'enabled' : 'paused'
})
const canReplace = computed(() => status.value === 'expired' && props.globalEnabled && props.secure && props.canReissue)
const inactive = computed(() => status.value === 'revoked' || status.value === 'expired')
const effectiveActions = computed(() => activeClientActions(props.client, props.now, props.globalEnabled))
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
))

const restrictedScopes = computed(() => SCOPE_KEYS.filter(key => Array.isArray(props.client[key]) && props.client[key].length))
const SCOPE_PREVIEW = 8
const showServices = ref(false)
const visibleServiceIds = computed(() => {
  const ids = props.client.service_ids || []
  return showServices.value ? ids : ids.slice(0, SCOPE_PREVIEW)
})
const nodeIds = computed(() => expanded.value ? props.client.agent_ids || [] : [])
const loadingNodes = ref(false)
const nodeOptions = shallowRef([])
const nodeError = ref(false)
const nodeRevision = ref(0)
watch([nodeIds, nodeRevision], async ([ids], _, onCleanup) => {
  nodeError.value = false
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
      if (!cancelled) nodeError.value = true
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
const expiring = computed(() => isExpiringClient(props.client, props.now))
const expiryTime = computed(() => props.client.expires_at ? formatDate(props.client.expires_at) : t('mcpCenter.clients.neverExpires'))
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
  return Number.isNaN(date.getTime()) ? '—' : formatPanelDateTime(date) + ' · ' + panelTimeZone.value
}
</script>

<style scoped>
.mcp-client {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  padding-block: var(--space-3);
  overflow-wrap: anywhere;
}

.mcp-client--expired {
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
}
.mcp-client--expired .client-panel { grid-column: 1 / -1; }
.client-summary {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  grid-template-areas: 'icon title expiry arrow' 'icon meta expiry arrow';
  align-items: center;
  gap: var(--space-1) var(--space-3);
  min-width: 0;
  padding: 0;
  border: none;
  background: none;
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.client-icon {
  grid-area: icon;
  display: grid;
  place-items: center;
  width: 2.375rem;
  height: 2.375rem;
  font-size: 1.25rem;
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}
.client-icon--inactive { color: var(--color-text-muted); }
.client-identity, .client-meta, .client-actions, .client-expiry, .client-chevron, .client-services {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}
.client-identity {
  grid-area: title;
  gap: var(--space-1) var(--space-2);
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
}
.client-identity code { font: var(--text-xs)/1.4 var(--font-mono); }
.client-summary:hover .client-identity, .client-summary:hover .client-chevron { color: var(--color-primary); }
.client-identity code, .client-meta, .client-expiry, .client-chevron, dt {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.client-chevron { grid-area: arrow; padding: var(--space-1); }
.client-expiry { grid-area: expiry; gap: var(--space-1); font-variant-numeric: tabular-nums; }
.client-expiry [aria-hidden] { font-size: 1rem; }
.client-meta { grid-area: meta; line-height: 1.6; }
.warning, .client-node-error { color: var(--color-warning-text); }
.client-node-error { display: block; }
.client-rights--write { color: var(--color-text-primary); font-weight: var(--font-medium); }
.client-panel {
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.client-actions {
  gap: var(--space-1);
  padding-bottom: var(--space-2);
  margin-bottom: var(--space-3);
  border-bottom: 1px solid var(--color-border-default);
}
.client-actions .btn { padding-inline: var(--space-2); }
.client-actions .revoke { color: var(--color-danger-text); margin-inline-start: auto; }
.client-services { gap: var(--space-1) var(--space-2); }
.client-services a {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2rem;
  padding-inline: var(--space-1);
  font: var(--text-sm)/1.4 var(--font-mono);
  color: var(--color-primary);
  text-decoration: none;
}
.client-services a:hover { text-decoration: underline; }
.client-details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: var(--space-2) 0;
  line-height: 1.6;
  font-size: var(--text-sm);
}

dd { margin: 0; }
.client-permissions dt { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); }
.client-tools {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1) 0;
  font: inherit;
  background: transparent;
  border: 0;
  color: var(--color-primary);
  cursor: pointer;
}
.client-tools:hover { text-decoration: underline; }
.client-action-list { display: flex; flex-wrap: wrap; gap: 0 var(--space-2); }
.client-action-list span { min-width: 0; }
.client-scope dd {
  max-height: 10rem;
  overflow: auto;
}
.client-node { display: inline-flex; align-items: center; gap: var(--space-1); max-width: 100%; margin-inline-end: var(--space-3); }

@container mcp (max-width: 600px) {
  .client-summary {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: 'title arrow' 'meta arrow' 'expiry arrow';
    column-gap: var(--space-2);
  }
  .client-icon { display: none; }
  .client-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .client-actions .btn { margin: 0; font-size: var(--text-xs); padding-inline: var(--space-1); }
  .client-panel { padding: var(--space-3); }
  .client-key, .client-permissions, .client-scope { grid-column: 1 / -1; }
}
@container mcp (max-width: 370px) {
  .client-details { grid-template-columns: minmax(0, 1fr); }
  .client-actions .btn span { display: none; }
}
</style>
